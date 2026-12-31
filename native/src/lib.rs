//! C ABI over `udlex-rs` for the Go binding. It parses arguments, calls the
//! crate and copies the answer into the caller's buffer; it decides nothing
//! about lemmas.
//!
//! * A batch is one byte buffer plus `count + 1` offsets, so a sentence crosses
//!   the boundary once.
//! * The caller owns the output buffer. If it is too small, the call returns
//!   [`UDLEX_MORE_SPACE`] and the exact size.
//! * A lemma equal to its token is not copied: `out_same` (or [`UDLEX_SAME`])
//!   tells the caller to reuse its own string.
//!
//! An error is a negative code plus text in the library-owned `err` buffer; free
//! it with [`udlex_bytes_free`].

use std::panic::{AssertUnwindSafe, catch_unwind};
use std::path::Path;

use udlex_rs::{Lexicon, Options, RuntimeLexicon, Source, UserDictionary};

// --- Return codes --------------------------------------------------------

/// The answer is in the output buffer.
pub const UDLEX_OK: i32 = 0;
/// The answer equals the input; the output buffer is untouched.
pub const UDLEX_SAME: i32 = 1;
/// The output buffer is too small; `out_len` holds the required size.
pub const UDLEX_MORE_SPACE: i32 = 2;

/// Invalid argument: null pointer, broken offsets or a wrong length.
pub const UDLEX_ERR_ARG: i32 = -1;
/// The input is not UTF-8, or a token bound splits a character.
pub const UDLEX_ERR_UTF8: i32 = -2;
/// The dictionary is missing, damaged or in an unsupported format.
pub const UDLEX_ERR_OPEN: i32 = -3;
/// The span is empty or has leading or trailing whitespace.
pub const UDLEX_ERR_SURFACE: i32 = -4;
/// A panic inside the library, caught so that it does not unwind through C.
pub const UDLEX_ERR_PANIC: i32 = -6;

// --- Call flags ----------------------------------------------------------

/// The token starts a sentence.
pub const UDLEX_SENTENCE_INITIAL: u8 = 1;
/// Return the input without a lookup.
pub const UDLEX_PROTECTED: u8 = 2;
/// Look only in the entity table.
pub const UDLEX_ENTITY: u8 = 4;

/// A buffer owned by the library: error text or JSON.
///
/// Free it only with [`udlex_bytes_free`]: the caller's allocator may differ
/// from Rust's.
#[repr(C)]
#[derive(Debug)]
pub struct UdlexBytes {
    /// Start of the buffer; null if it is empty.
    pub ptr: *mut u8,
    /// Length in bytes.
    pub len: usize,
}

impl UdlexBytes {
    const EMPTY: Self = Self {
        ptr: std::ptr::null_mut(),
        len: 0,
    };

    fn owned(text: String) -> Self {
        let boxed = text.into_bytes().into_boxed_slice();
        let len = boxed.len();
        if len == 0 {
            return Self::EMPTY;
        }
        Self {
            ptr: Box::into_raw(boxed).cast::<u8>(),
            len,
        }
    }
}

/// Tables that a lexicon may use; mirrors `udlex_rs::Options`.
///
/// Zero is off, any other value is on. `NULL` instead of the struct selects the
/// defaults.
#[repr(C)]
#[derive(Debug, Clone, Copy)]
pub struct UdlexOptions {
    /// Entity table.
    pub use_entities: u8,
    /// Entity table with a lowercase key; [`UDLEX_PROBE_DEFAULT`] leaves the
    /// choice to the dictionary.
    pub use_entities_lower: u8,
    /// Treebank vocabulary, exact form.
    pub use_exact: u8,
    /// Treebank vocabulary, lowercase table.
    pub use_lower: u8,
    /// Treebank vocabulary, exact table with a lowercase key.
    pub use_exact_lower: u8,
    /// Merged dictionary table.
    pub use_external: u8,
    /// Merged dictionary table with a lowercase key.
    pub use_external_lower: u8,
    /// Guesses for unknown words.
    pub use_rules: u8,
    /// Return every input without a lookup.
    pub protected: u8,
}

/// `use_entities_lower`: do what the dictionary asks for.
pub const UDLEX_PROBE_DEFAULT: u8 = 2;

impl From<UdlexOptions> for Options {
    fn from(value: UdlexOptions) -> Self {
        Self {
            use_entities: value.use_entities != 0,
            use_entities_lower: !matches!(value.use_entities_lower, 0 | UDLEX_PROBE_DEFAULT),
            use_exact: value.use_exact != 0,
            use_lower: value.use_lower != 0,
            use_exact_lower: value.use_exact_lower != 0,
            use_external: value.use_external != 0,
            use_external_lower: value.use_external_lower != 0,
            use_rules: value.use_rules != 0,
            // Plain open and load never use a user dictionary; only the
            // layered functions attach one.
            use_user: false,
            protected: value.protected != 0,
        }
    }
}

/// An open dictionary. Opaque to C.
#[derive(Debug)]
pub struct UdlexLexicon {
    inner: RuntimeLexicon,
    options: Options,
    /// Lowercase entity retry of span calls. Only spans follow the dictionary's
    /// own setting; for single tokens the retry stays an explicit option.
    span_lower: bool,
}

// --- Arguments -----------------------------------------------------------

/// A return code and its error text.
struct Failure(i32, String);

type Outcome = Result<i32, Failure>;

fn require<T>(ptr: *mut T, what: &str) -> Result<(), Failure> {
    if ptr.is_null() {
        return Err(Failure(UDLEX_ERR_ARG, format!("{what}: null pointer")));
    }
    Ok(())
}

/// # Safety
///
/// `ptr` is null with `len == 0`, or points to `len` bytes that live until the
/// call returns.
unsafe fn borrow_str<'a>(ptr: *const u8, len: usize, what: &str) -> Result<&'a str, Failure> {
    if len == 0 {
        return Ok("");
    }
    if ptr.is_null() {
        return Err(Failure(UDLEX_ERR_ARG, format!("{what}: null pointer")));
    }
    let bytes = unsafe { std::slice::from_raw_parts(ptr, len) };
    std::str::from_utf8(bytes)
        .map_err(|error| Failure(UDLEX_ERR_UTF8, format!("{what}: not UTF-8: {error}")))
}

/// Splits a batch into tokens. UTF-8 is checked once for the whole buffer, and
/// `str::get` refuses bounds that split a character.
///
/// # Safety
///
/// The pointers describe buffers of the given lengths that live until the call
/// returns.
unsafe fn borrow_tokens<'a>(
    data: *const u8,
    data_len: usize,
    offsets: *const u32,
    count: usize,
    what: &str,
) -> Result<Vec<&'a str>, Failure> {
    if count == 0 {
        return Ok(Vec::new());
    }
    if offsets.is_null() {
        return Err(Failure(UDLEX_ERR_ARG, format!("{what}: null offsets")));
    }
    let text = unsafe { borrow_str(data, data_len, what) }?;
    let Some(bounds) = count.checked_add(1) else {
        return Err(Failure(UDLEX_ERR_ARG, format!("{what}: count overflow")));
    };
    let offsets = unsafe { std::slice::from_raw_parts(offsets, bounds) };
    let mut tokens = Vec::with_capacity(count);
    for index in 0..count {
        let (Some(&start), Some(&end)) = (offsets.get(index), offsets.get(index.saturating_add(1)))
        else {
            return Err(Failure(
                UDLEX_ERR_ARG,
                format!("{what}: offset out of range"),
            ));
        };
        let (start, end) = (start as usize, end as usize);
        if start > end {
            return Err(Failure(
                UDLEX_ERR_ARG,
                format!("{what}: offsets decrease at token {index}"),
            ));
        }
        let Some(token) = text.get(start..end) else {
            return Err(Failure(
                UDLEX_ERR_UTF8,
                format!("{what}: token {index} splits a character or ends past the buffer"),
            ));
        };
        tokens.push(token);
    }
    Ok(tokens)
}

/// # Safety
///
/// `ptr` is null or points to `count` bytes.
unsafe fn borrow_flags<'a>(ptr: *const u8, count: usize) -> Option<&'a [u8]> {
    if ptr.is_null() || count == 0 {
        return None;
    }
    Some(unsafe { std::slice::from_raw_parts(ptr, count) })
}

/// Writes answers while they fit and always counts the full size, so that one
/// retry is enough.
struct Sink {
    ptr: *mut u8,
    cap: usize,
    written: usize,
    overflow: bool,
}

impl Sink {
    unsafe fn new(ptr: *mut u8, cap: usize) -> Self {
        Self {
            ptr,
            cap: if ptr.is_null() { 0 } else { cap },
            written: 0,
            overflow: false,
        }
    }

    fn push(&mut self, bytes: &[u8]) {
        let Some(end) = self.written.checked_add(bytes.len()) else {
            self.overflow = true;
            return;
        };
        if end > self.cap {
            self.overflow = true;
            self.written = end;
            return;
        }
        if !bytes.is_empty() {
            // Input and output do not overlap: the header requires it.
            unsafe {
                std::ptr::copy_nonoverlapping(
                    bytes.as_ptr(),
                    self.ptr.add(self.written),
                    bytes.len(),
                );
            };
        }
        self.written = end;
    }

    fn status(&self) -> i32 {
        if self.overflow {
            UDLEX_MORE_SPACE
        } else {
            UDLEX_OK
        }
    }
}

// --- Boundary ------------------------------------------------------------

/// The only place that catches panics.
unsafe fn boundary<F: FnOnce() -> Outcome>(err: *mut UdlexBytes, body: F) -> i32 {
    if !err.is_null() {
        unsafe { std::ptr::write(err, UdlexBytes::EMPTY) };
    }
    let outcome = catch_unwind(AssertUnwindSafe(body)).unwrap_or_else(|_| {
        Err(Failure(
            UDLEX_ERR_PANIC,
            "internal panic in udlex".to_owned(),
        ))
    });
    match outcome {
        Ok(status) => status,
        Err(Failure(code, message)) => {
            if !err.is_null() {
                unsafe { std::ptr::write(err, UdlexBytes::owned(message)) };
            }
            code
        }
    }
}

fn open_failure(error: &udlex_rs::Error) -> Failure {
    Failure(UDLEX_ERR_OPEN, error.to_string())
}

unsafe fn lexicon_ref<'a>(handle: *const UdlexLexicon) -> Result<&'a UdlexLexicon, Failure> {
    if handle.is_null() {
        return Err(Failure(UDLEX_ERR_ARG, "null lexicon".to_owned()));
    }
    Ok(unsafe { &*handle })
}

fn call_options(base: Options, flags: u8) -> Options {
    base.for_call(flags & UDLEX_PROTECTED != 0, flags & UDLEX_ENTITY != 0)
}

/// Writes one answer. An answer equal to `input` returns [`UDLEX_SAME`] without
/// a copy; `None` means that the surface was joined here.
unsafe fn deliver(
    text: &str,
    input: Option<&str>,
    source: Source,
    out: *mut u8,
    cap: usize,
    out_len: *mut usize,
    out_source: *mut u8,
) -> i32 {
    if !out_source.is_null() {
        unsafe { std::ptr::write(out_source, source.code()) };
    }
    if !out_len.is_null() {
        unsafe { std::ptr::write(out_len, text.len()) };
    }
    if input == Some(text) {
        return UDLEX_SAME;
    }
    if text.is_empty() {
        // With MORE_SPACE the caller would grow its buffer to 0 and call again.
        return UDLEX_OK;
    }
    if text.len() > cap || out.is_null() {
        return UDLEX_MORE_SPACE;
    }
    let mut sink = unsafe { Sink::new(out, cap) };
    sink.push(text.as_bytes());
    sink.status()
}

// --- Open and close ------------------------------------------------------

/// Version of this crate, null-terminated.
#[unsafe(no_mangle)]
pub extern "C" fn udlex_version() -> *const std::ffi::c_char {
    concat!(env!("CARGO_PKG_VERSION"), "\0")
        .as_ptr()
        .cast::<std::ffi::c_char>()
}

/// Frees a buffer returned by the library.
///
/// # Safety
///
/// `bytes` came from this library and has not been freed.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn udlex_bytes_free(bytes: UdlexBytes) {
    if bytes.ptr.is_null() || bytes.len == 0 {
        return;
    }
    let slice = std::ptr::slice_from_raw_parts_mut(bytes.ptr, bytes.len);
    drop(unsafe { Box::from_raw(slice) });
}

/// Opens a compiled dictionary directory.
///
/// `span_case` and `span_multiword` override the dictionary's span rules; `NULL`
/// keeps them.
///
/// # Safety
///
/// Pointers are valid for the given lengths, and `out` for one pointer.
#[unsafe(no_mangle)]
#[allow(clippy::too_many_arguments)]
pub unsafe extern "C" fn udlex_open(
    path: *const u8,
    path_len: usize,
    options: *const UdlexOptions,
    span_case: *const u8,
    span_case_len: usize,
    span_multiword: *const u8,
    span_multiword_len: usize,
    out: *mut *mut UdlexLexicon,
    err: *mut UdlexBytes,
) -> i32 {
    unsafe {
        open_with(
            options,
            (span_case, span_case_len),
            (span_multiword, span_multiword_len),
            out,
            err,
            |_| {
                let path = borrow_str(path, path_len, "path")?;
                let base = Lexicon::open(Path::new(path)).map_err(|e| open_failure(&e))?;
                Ok(RuntimeLexicon::Base(Box::new(base)))
            },
        )
    }
}

/// Opens one language of a bundle, for example `rus` or `ru_taiga`.
///
/// # Safety
///
/// Pointers are valid for the given lengths, and `out` for one pointer.
#[unsafe(no_mangle)]
#[allow(clippy::too_many_arguments)]
pub unsafe extern "C" fn udlex_load(
    bundle: *const u8,
    bundle_len: usize,
    language: *const u8,
    language_len: usize,
    options: *const UdlexOptions,
    span_case: *const u8,
    span_case_len: usize,
    span_multiword: *const u8,
    span_multiword_len: usize,
    out: *mut *mut UdlexLexicon,
    err: *mut UdlexBytes,
) -> i32 {
    unsafe {
        open_with(
            options,
            (span_case, span_case_len),
            (span_multiword, span_multiword_len),
            out,
            err,
            |_| {
                let bundle = borrow_str(bundle, bundle_len, "bundle")?;
                let language = borrow_str(language, language_len, "language")?;
                let base =
                    udlex_rs::load(Path::new(bundle), language).map_err(|e| open_failure(&e))?;
                Ok(RuntimeLexicon::Base(Box::new(base)))
            },
        )
    }
}

/// [`udlex_open`] with a user bundle.
///
/// A missing or damaged user bundle is an error even with `use_user == 0`, which
/// only turns off lookups in it. A valid one without this language adds nothing.
///
/// # Safety
///
/// Pointers are valid for the given lengths, and `out` for one pointer.
#[unsafe(no_mangle)]
#[allow(clippy::too_many_arguments)]
pub unsafe extern "C" fn udlex_open_layered(
    path: *const u8,
    path_len: usize,
    user_bundle: *const u8,
    user_bundle_len: usize,
    use_user: u8,
    options: *const UdlexOptions,
    span_case: *const u8,
    span_case_len: usize,
    span_multiword: *const u8,
    span_multiword_len: usize,
    out: *mut *mut UdlexLexicon,
    err: *mut UdlexBytes,
) -> i32 {
    unsafe {
        open_with(
            options,
            (span_case, span_case_len),
            (span_multiword, span_multiword_len),
            out,
            err,
            |options| {
                let path = borrow_str(path, path_len, "path")?;
                let user_bundle = borrow_str(user_bundle, user_bundle_len, "user_bundle")?;
                options.use_user = use_user != 0;
                let base = Lexicon::open(Path::new(path)).map_err(|e| open_failure(&e))?;
                attach_user(base, Path::new(user_bundle))
            },
        )
    }
}

/// [`udlex_load`] with a user bundle; see [`udlex_open_layered`].
///
/// # Safety
///
/// Pointers are valid for the given lengths, and `out` for one pointer.
#[unsafe(no_mangle)]
#[allow(clippy::too_many_arguments)]
pub unsafe extern "C" fn udlex_load_layered(
    bundle: *const u8,
    bundle_len: usize,
    language: *const u8,
    language_len: usize,
    user_bundle: *const u8,
    user_bundle_len: usize,
    use_user: u8,
    options: *const UdlexOptions,
    span_case: *const u8,
    span_case_len: usize,
    span_multiword: *const u8,
    span_multiword_len: usize,
    out: *mut *mut UdlexLexicon,
    err: *mut UdlexBytes,
) -> i32 {
    unsafe {
        open_with(
            options,
            (span_case, span_case_len),
            (span_multiword, span_multiword_len),
            out,
            err,
            |options| {
                let bundle = borrow_str(bundle, bundle_len, "bundle")?;
                let language = borrow_str(language, language_len, "language")?;
                let user_bundle = borrow_str(user_bundle, user_bundle_len, "user_bundle")?;
                options.use_user = use_user != 0;
                let base =
                    udlex_rs::load(Path::new(bundle), language).map_err(|e| open_failure(&e))?;
                attach_user(base, Path::new(user_bundle))
            },
        )
    }
}

/// Common body of the four open functions.
///
/// # Safety
///
/// Pointers are valid for the given lengths, and `out` for one pointer.
unsafe fn open_with(
    options: *const UdlexOptions,
    span_case: (*const u8, usize),
    span_multiword: (*const u8, usize),
    out: *mut *mut UdlexLexicon,
    err: *mut UdlexBytes,
    open: impl FnOnce(&mut Options) -> Result<RuntimeLexicon, Failure>,
) -> i32 {
    unsafe {
        boundary(err, || {
            let (mut options, lower_by_generation) = read_options(options);
            let inner = open(&mut options)?;
            publish(
                inner,
                options,
                lower_by_generation,
                borrow_opt(span_case.0, span_case.1, "span_case")?,
                borrow_opt(span_multiword.0, span_multiword.1, "span_multiword")?,
                out,
            )
        })
    }
}

fn attach_user(base: Lexicon, user_bundle: &Path) -> Result<RuntimeLexicon, Failure> {
    let user = UserDictionary::open_from_bundle(user_bundle, &base.meta().iso639_3)
        .map_err(|error| open_failure(&error))?;
    RuntimeLexicon::new(base, user).map_err(|error| open_failure(&error))
}

/// Options, and whether the dictionary decides on the lowercase entity retry.
unsafe fn read_options(options: *const UdlexOptions) -> (Options, bool) {
    if options.is_null() {
        (Options::default(), true)
    } else {
        let raw = unsafe { *options };
        (
            Options::from(raw),
            raw.use_entities_lower == UDLEX_PROBE_DEFAULT,
        )
    }
}

/// `NULL` means "not set", not an empty string.
unsafe fn borrow_opt<'a>(
    ptr: *const u8,
    len: usize,
    what: &str,
) -> Result<Option<&'a str>, Failure> {
    if ptr.is_null() {
        return Ok(None);
    }
    unsafe { borrow_str(ptr, len, what) }.map(Some)
}

fn publish(
    mut inner: RuntimeLexicon,
    options: Options,
    lower_by_generation: bool,
    span_case: Option<&str>,
    span_multiword: Option<&str>,
    out: *mut *mut UdlexLexicon,
) -> Outcome {
    require(out, "out")?;
    apply_conventions(&mut inner, span_case, span_multiword)?;
    let span_lower = if lower_by_generation {
        inner.base().span_options().use_entities_lower
    } else {
        options.use_entities_lower
    };
    let lexicon = UdlexLexicon {
        inner,
        options,
        span_lower,
    };
    unsafe { std::ptr::write(out, Box::into_raw(Box::new(lexicon))) };
    Ok(UDLEX_OK)
}

/// Overrides the span rules, for evaluating dictionaries.
fn apply_conventions(
    inner: &mut RuntimeLexicon,
    span_case: Option<&str>,
    span_multiword: Option<&str>,
) -> Result<(), Failure> {
    if span_case.is_none() && span_multiword.is_none() {
        return Ok(());
    }
    let mut conventions = inner.span_conventions();
    if let Some(value) = span_case {
        let policy = udlex_rs::format::SpanCase::parse(value).ok_or_else(|| {
            Failure(
                UDLEX_ERR_ARG,
                format!("span_case: expected \"transfer\" or \"verbatim\", got {value:?}"),
            )
        })?;
        conventions.case_transfer = policy.transfers();
    }
    if let Some(value) = span_multiword {
        let policy = udlex_rs::format::SpanMultiword::parse(value).ok_or_else(|| {
            Failure(
                UDLEX_ERR_ARG,
                format!(
                    "span_multiword: expected \"identity\", \"compose\" or \"head\", got {value:?}"
                ),
            )
        })?;
        conventions.multiword = policy;
    }
    inner.set_span_conventions(conventions);
    Ok(())
}

/// Closes a dictionary. `NULL` is allowed.
///
/// # Safety
///
/// `lexicon` came from this library, is not in use and has not been closed.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn udlex_close(lexicon: *mut UdlexLexicon) {
    if lexicon.is_null() {
        return;
    }
    drop(unsafe { Box::from_raw(lexicon) });
}

// --- Format --------------------------------------------------------------

/// Whether this build reads dictionaries of the format version.
#[unsafe(no_mangle)]
pub extern "C" fn udlex_format_supported(format_version: u32) -> u8 {
    u8::from(udlex_rs::FormatRange::READ.accepts(format_version))
}

/// What to do about a format that this build does not read.
///
/// # Safety
///
/// `out` points to one `UdlexBytes`.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn udlex_format_remedy(
    format_version: u32,
    out: *mut UdlexBytes,
    err: *mut UdlexBytes,
) -> i32 {
    unsafe {
        boundary(err, || {
            require(out, "out")?;
            let remedy = udlex_rs::FormatRange::READ.remedy(format_version);
            std::ptr::write(out, UdlexBytes::owned(remedy.to_owned()));
            Ok(UDLEX_OK)
        })
    }
}

#[derive(serde::Serialize)]
struct ConstantsView {
    version: &'static str,
    format_version: u32,
    min_format_version: u32,
    format_range: String,
    min_core_release: &'static str,
    entity_encoding: &'static str,
    normalization: &'static str,
    phrase_codec: &'static str,
    phrase_separator: String,
    phrase_tail: usize,
    sources: [&'static str; 6],
}

/// Format constants as one JSON object.
///
/// # Safety
///
/// `out` points to one `UdlexBytes`.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn udlex_constants_json(out: *mut UdlexBytes, err: *mut UdlexBytes) -> i32 {
    unsafe {
        boundary(err, || {
            let view = ConstantsView {
                version: env!("CARGO_PKG_VERSION"),
                format_version: udlex_rs::FORMAT_VERSION,
                min_format_version: udlex_rs::MIN_FORMAT_VERSION,
                format_range: udlex_rs::FormatRange::READ.to_string(),
                min_core_release: udlex_rs::format::MIN_CORE_RELEASE,
                entity_encoding: udlex_rs::ENTITY_ENCODING,
                normalization: udlex_rs::NORMALIZATION,
                phrase_codec: udlex_rs::PHRASE_CODEC,
                phrase_separator: udlex_rs::PHRASE_SEPARATOR.to_string(),
                phrase_tail: udlex_rs::PHRASE_TAIL,
                sources: udlex_rs::SOURCES,
            };
            emit_json(&view, out)
        })
    }
}

// --- Metadata ------------------------------------------------------------

#[derive(serde::Serialize)]
struct MetaView<'a> {
    name: &'a str,
    language: &'a str,
    iso639_3: &'a str,
    source: &'a str,
    variant: &'a str,
    selected_on: Option<&'a str>,
    training_tokens: u64,
    entries: u64,
    accuracy: Option<f64>,
    baseline: Option<f64>,
    is_useful: Option<bool>,
    base_accuracy: Option<f64>,
    base_baseline: Option<f64>,
    base_is_useful: Option<bool>,
    has_user_dictionary: bool,
    user_entries: u64,
    user_generation: Option<&'a str>,
    generation: Option<&'a str>,
    format_version: u32,
    normalization: &'a str,
    span_case: Option<&'a str>,
    span_multiword: Option<&'a str>,
    // Rules in effect; they differ from the dictionary's only after an override.
    effective_span_case: &'static str,
    effective_span_multiword: &'static str,
    entity_lower: bool,
    effective_entities_lower: bool,
}

#[derive(serde::Serialize)]
struct LanguageView {
    iso639_3: String,
    name: String,
    lexicon: String,
    variant: String,
    training_tokens: u64,
    entries: u64,
    accuracy: Option<f64>,
    baseline: Option<f64>,
    is_useful: Option<bool>,
    selected_on: Option<String>,
    selection_accuracy: Option<f64>,
    selection_baseline: Option<f64>,
}

fn emit_json(value: &impl serde::Serialize, out: *mut UdlexBytes) -> Outcome {
    require(out, "out")?;
    let text = serde_json::to_string(value)
        .map_err(|error| Failure(UDLEX_ERR_ARG, format!("cannot write JSON: {error}")))?;
    unsafe { std::ptr::write(out, UdlexBytes::owned(text)) };
    Ok(UDLEX_OK)
}

/// Metadata of an open dictionary as one JSON object.
///
/// # Safety
///
/// `lexicon` is open, and `out` points to one `UdlexBytes`.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn udlex_meta_json(
    lexicon: *const UdlexLexicon,
    out: *mut UdlexBytes,
    err: *mut UdlexBytes,
) -> i32 {
    unsafe {
        boundary(err, || {
            let lexicon = lexicon_ref(lexicon)?;
            let meta = lexicon.inner.meta();
            let conventions = lexicon.inner.span_conventions();
            // The same four tables that `udlex_languages_json` counts.
            let entries = ["exact", "lower", "external", "entities"]
                .into_iter()
                .filter_map(|table| meta.entries.get(table).copied())
                .fold(0u64, u64::saturating_add);
            let view = MetaView {
                name: &meta.name,
                language: &meta.language,
                iso639_3: &meta.iso639_3,
                source: &meta.source,
                variant: &meta.variant,
                selected_on: meta.selected_on.as_deref(),
                training_tokens: meta.training_tokens,
                entries,
                accuracy: (!lexicon.inner.has_user_dictionary())
                    .then_some(meta.accuracy)
                    .flatten(),
                baseline: (!lexicon.inner.has_user_dictionary())
                    .then_some(meta.baseline)
                    .flatten(),
                is_useful: lexicon.inner.composite_is_useful(),
                base_accuracy: meta.accuracy,
                base_baseline: meta.baseline,
                base_is_useful: lexicon.inner.base().is_useful(),
                has_user_dictionary: lexicon.inner.has_user_dictionary(),
                user_entries: lexicon.inner.user_entries(),
                user_generation: lexicon.inner.user_generation(),
                generation: meta.generation.as_deref(),
                format_version: meta.format_version,
                normalization: &meta.normalization,
                span_case: meta.span_case.as_deref(),
                span_multiword: meta.span_multiword.as_deref(),
                effective_span_case: if conventions.case_transfer {
                    udlex_rs::format::SpanCase::Transfer.name()
                } else {
                    udlex_rs::format::SpanCase::Verbatim.name()
                },
                effective_span_multiword: conventions.multiword.name(),
                entity_lower: meta.entity_lower,
                effective_entities_lower: lexicon.span_lower,
            };
            emit_json(&view, out)
        })
    }
}

/// Dictionaries of a bundle as one JSON array.
///
/// # Safety
///
/// Pointers are valid for the given lengths.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn udlex_languages_json(
    bundle: *const u8,
    bundle_len: usize,
    out: *mut UdlexBytes,
    err: *mut UdlexBytes,
) -> i32 {
    unsafe {
        boundary(err, || {
            let bundle = borrow_str(bundle, bundle_len, "bundle")?;
            let languages = udlex_rs::languages(Path::new(bundle)).map_err(|e| open_failure(&e))?;
            let view: Vec<LanguageView> = languages
                .into_iter()
                .map(|language| LanguageView {
                    iso639_3: language.iso639_3,
                    name: language.name,
                    lexicon: language.lexicon,
                    variant: language.variant,
                    training_tokens: language.training_tokens,
                    entries: language.entries,
                    accuracy: language.accuracy,
                    baseline: language.baseline,
                    is_useful: language.is_useful,
                    selected_on: language.selected_on,
                    selection_accuracy: language.selection_accuracy,
                    selection_baseline: language.selection_baseline,
                })
                .collect();
            emit_json(&view, out)
        })
    }
}

// --- Tokens --------------------------------------------------------------

/// Lemma of one token.
///
/// # Safety
///
/// Pointers are valid for the given lengths and do not overlap `out`.
#[unsafe(no_mangle)]
#[allow(clippy::too_many_arguments)]
pub unsafe extern "C" fn udlex_lemma(
    lexicon: *const UdlexLexicon,
    token: *const u8,
    token_len: usize,
    flags: u8,
    out: *mut u8,
    out_cap: usize,
    out_len: *mut usize,
    out_source: *mut u8,
    err: *mut UdlexBytes,
) -> i32 {
    unsafe {
        boundary(err, || {
            let lexicon = lexicon_ref(lexicon)?;
            let token = borrow_str(token, token_len, "token")?;
            let options = call_options(lexicon.options, flags);
            let answer =
                lexicon
                    .inner
                    .lemma_with_info(token, flags & UDLEX_SENTENCE_INITIAL != 0, options);
            Ok(deliver(
                &answer.lemma,
                Some(token),
                answer.source,
                out,
                out_cap,
                out_len,
                out_source,
            ))
        })
    }
}

/// Whether any table holds the token; guesses do not count.
///
/// # Safety
///
/// Pointers are valid for the given lengths.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn udlex_knows(
    lexicon: *const UdlexLexicon,
    token: *const u8,
    token_len: usize,
    flags: u8,
    out: *mut u8,
    err: *mut UdlexBytes,
) -> i32 {
    unsafe {
        boundary(err, || {
            let lexicon = lexicon_ref(lexicon)?;
            let token = borrow_str(token, token_len, "token")?;
            let options = call_options(lexicon.options, flags);
            require(out, "out")?;
            let known =
                lexicon
                    .inner
                    .knows_with(token, flags & UDLEX_SENTENCE_INITIAL != 0, options);
            std::ptr::write(out, u8::from(known));
            Ok(UDLEX_OK)
        })
    }
}

/// Lemmatizes a batch of tokens.
///
/// `flags` is `NULL` (only the first token starts a sentence) or `count` bytes of
/// [`UDLEX_SENTENCE_INITIAL`], [`UDLEX_PROTECTED`] and [`UDLEX_ENTITY`].
/// `out_offsets` holds `count + 1` elements. `out_same` holds `count` flags: 1
/// means that the lemma equals its token. `out_sources` is `NULL` or receives
/// `count` [`Source`] codes.
///
/// # Safety
///
/// Pointers are valid for the given lengths; input and output do not overlap.
#[unsafe(no_mangle)]
#[allow(clippy::too_many_arguments)]
pub unsafe extern "C" fn udlex_lemmatize(
    lexicon: *const UdlexLexicon,
    data: *const u8,
    data_len: usize,
    offsets: *const u32,
    count: usize,
    flags: *const u8,
    out_data: *mut u8,
    out_cap: usize,
    out_offsets: *mut u32,
    out_same: *mut u8,
    out_sources: *mut u8,
    out_len: *mut usize,
    err: *mut UdlexBytes,
) -> i32 {
    unsafe {
        boundary(err, || {
            let lexicon = lexicon_ref(lexicon)?;
            let tokens = borrow_tokens(data, data_len, offsets, count, "tokens")?;
            let out = (
                out_data,
                out_cap,
                out_offsets,
                out_same,
                out_sources,
                out_len,
            );
            lemmatize_batch(lexicon, &tokens, flags, out, |_, token, flag, options| {
                lexicon
                    .inner
                    .lemma_with_info(token, flag & UDLEX_SENTENCE_INITIAL != 0, options)
            })
        })
    }
}

/// [`udlex_lemmatize`] with hints for ambiguous words.
///
/// `upos_offsets` is `NULL` or `count + 1` offsets into `upos_data`, one tag per
/// token; an empty tag gives no hint. With `neighbours != 0` two words on
/// each side also count, up to the sentence starts in `flags`. A lemma chosen by
/// a hint has the source `context`.
///
/// # Safety
///
/// As for [`udlex_lemmatize`].
#[unsafe(no_mangle)]
#[allow(clippy::too_many_arguments)]
pub unsafe extern "C" fn udlex_lemmatize_context(
    lexicon: *const UdlexLexicon,
    data: *const u8,
    data_len: usize,
    offsets: *const u32,
    count: usize,
    flags: *const u8,
    upos_data: *const u8,
    upos_len: usize,
    upos_offsets: *const u32,
    neighbours: u8,
    out_data: *mut u8,
    out_cap: usize,
    out_offsets: *mut u32,
    out_same: *mut u8,
    out_sources: *mut u8,
    out_len: *mut usize,
    err: *mut UdlexBytes,
) -> i32 {
    unsafe {
        boundary(err, || {
            let lexicon = lexicon_ref(lexicon)?;
            let tokens = borrow_tokens(data, data_len, offsets, count, "tokens")?;
            let upos = if upos_offsets.is_null() {
                None
            } else {
                Some(borrow_tokens(
                    upos_data,
                    upos_len,
                    upos_offsets,
                    count,
                    "upos",
                )?)
            };
            let masks = borrow_flags(flags, count);
            let opens = |index| flag_at(masks, index) & UDLEX_SENTENCE_INITIAL != 0;
            let out = (
                out_data,
                out_cap,
                out_offsets,
                out_same,
                out_sources,
                out_len,
            );
            lemmatize_batch(
                lexicon,
                &tokens,
                flags,
                out,
                |index, token, flag, options| {
                    let words = || udlex_rs::format::words_around(&tokens, index, opens);
                    lexicon.inner.lemma_among(
                        token,
                        flag & UDLEX_SENTENCE_INITIAL != 0,
                        options,
                        upos.as_ref().and_then(|tags| tags.get(index).copied()),
                        (neighbours != 0).then(words).unwrap_or_default(),
                    )
                },
            )
        })
    }
}

/// Without a mask only the first token starts a sentence.
fn flag_at(masks: Option<&[u8]>, index: usize) -> u8 {
    masks
        .and_then(|mask| mask.get(index).copied())
        .unwrap_or(if index == 0 {
            UDLEX_SENTENCE_INITIAL
        } else {
            0
        })
}

/// Output buffers of a batch: data, capacity, offsets, `same`, sources, length.
type BatchOut = (*mut u8, usize, *mut u32, *mut u8, *mut u8, *mut usize);

/// Common body of the batch functions.
///
/// # Safety
///
/// As for [`udlex_lemmatize`].
unsafe fn lemmatize_batch<'a>(
    lexicon: &'a UdlexLexicon,
    tokens: &[&'a str],
    flags: *const u8,
    (out_data, out_cap, out_offsets, out_same, out_sources, out_len): BatchOut,
    answer: impl Fn(usize, &'a str, u8, Options) -> udlex_rs::Answer<'a>,
) -> Outcome {
    unsafe {
        let count = tokens.len();
        if count == 0 {
            if !out_len.is_null() {
                std::ptr::write(out_len, 0);
            }
            if !out_offsets.is_null() {
                std::ptr::write(out_offsets, 0);
            }
            return Ok(UDLEX_OK);
        }
        require(out_offsets, "out_offsets")?;
        require(out_same, "out_same")?;
        let masks = borrow_flags(flags, count);
        let bounds = count
            .checked_add(1)
            .ok_or_else(|| Failure(UDLEX_ERR_ARG, "token count overflow".to_owned()))?;
        let out_offsets = std::slice::from_raw_parts_mut(out_offsets, bounds);
        let out_same = std::slice::from_raw_parts_mut(out_same, count);
        let mut sources = if out_sources.is_null() {
            None
        } else {
            Some(std::slice::from_raw_parts_mut(out_sources, count))
        };
        let mut sink = Sink::new(out_data, out_cap);
        if let Some(slot) = out_offsets.first_mut() {
            *slot = 0;
        }
        for (index, token) in tokens.iter().enumerate() {
            let flag = flag_at(masks, index);
            let options = call_options(lexicon.options, flag);
            let answer = answer(index, token, flag, options);
            let same = answer.lemma == *token;
            if let Some(slot) = out_same.get_mut(index) {
                *slot = u8::from(same);
            }
            if !same {
                sink.push(answer.lemma.as_bytes());
            }
            if let Some(slot) = out_offsets.get_mut(index.saturating_add(1)) {
                *slot = u32::try_from(sink.written).unwrap_or(u32::MAX);
            }
            if let Some(slot) = sources.as_mut().and_then(|sources| sources.get_mut(index)) {
                *slot = answer.source.code();
            }
        }
        if !out_len.is_null() {
            std::ptr::write(out_len, sink.written);
        }
        Ok(sink.status())
    }
}

// --- Spans ---------------------------------------------------------------

/// Canonical form of a mention given as text.
///
/// # Safety
///
/// Pointers are valid for the given lengths and do not overlap `out`.
#[unsafe(no_mangle)]
#[allow(clippy::too_many_arguments)]
pub unsafe extern "C" fn udlex_lemma_span_text(
    lexicon: *const UdlexLexicon,
    text: *const u8,
    text_len: usize,
    flags: u8,
    out: *mut u8,
    out_cap: usize,
    out_len: *mut usize,
    out_source: *mut u8,
    err: *mut UdlexBytes,
) -> i32 {
    unsafe {
        boundary(err, || {
            let lexicon = lexicon_ref(lexicon)?;
            let text = borrow_str(text, text_len, "text")?;
            let mut options = lexicon.options;
            options.use_entities_lower = lexicon.span_lower;
            options.protected |= flags & UDLEX_PROTECTED != 0;
            let (tokens, gaps) = udlex_rs::split_surface(text)
                .map_err(|error| Failure(UDLEX_ERR_SURFACE, error.to_string()))?;
            let separators = (!gaps.is_empty()).then_some(gaps.as_slice());
            let answer = lexicon.inner.lemma_span_with_info(
                text,
                &tokens,
                separators,
                flags & UDLEX_SENTENCE_INITIAL != 0,
                options,
            );
            Ok(deliver(
                &answer.lemma,
                Some(text),
                answer.source,
                out,
                out_cap,
                out_len,
                out_source,
            ))
        })
    }
}

/// Canonical form of a mention given as tokens and the separators between them.
/// Without separators the tokens are joined by single spaces.
///
/// # Safety
///
/// Pointers are valid for the given lengths; input and output do not overlap.
#[unsafe(no_mangle)]
#[allow(clippy::too_many_arguments)]
pub unsafe extern "C" fn udlex_lemma_span(
    lexicon: *const UdlexLexicon,
    data: *const u8,
    data_len: usize,
    offsets: *const u32,
    count: usize,
    sep_data: *const u8,
    sep_data_len: usize,
    sep_offsets: *const u32,
    sep_count: usize,
    has_separators: u8,
    flags: u8,
    out: *mut u8,
    out_cap: usize,
    out_len: *mut usize,
    out_source: *mut u8,
    err: *mut UdlexBytes,
) -> i32 {
    unsafe {
        boundary(err, || {
            let lexicon = lexicon_ref(lexicon)?;
            let tokens = borrow_tokens(data, data_len, offsets, count, "tokens")?;
            if tokens.is_empty() {
                return Err(Failure(
                    UDLEX_ERR_ARG,
                    "span is empty: at least one token is required".to_owned(),
                ));
            }
            let separators = if has_separators == 0 {
                None
            } else {
                Some(borrow_tokens(
                    sep_data,
                    sep_data_len,
                    sep_offsets,
                    sep_count,
                    "separators",
                )?)
            };
            let gaps = tokens.len().saturating_sub(1);
            if let Some(separators) = separators.as_ref()
                && separators.len() != gaps
            {
                return Err(Failure(
                    UDLEX_ERR_ARG,
                    format!("separators: got {} elements, want {gaps}", separators.len()),
                ));
            }
            let surface = join_surface(&tokens, separators.as_deref());
            if surface.is_empty() {
                return Err(Failure(UDLEX_ERR_SURFACE, "span text is empty".to_owned()));
            }
            let mut options = lexicon.options;
            options.use_entities_lower = lexicon.span_lower;
            options.protected |= flags & UDLEX_PROTECTED != 0;
            let sentence_initial = flags & UDLEX_SENTENCE_INITIAL != 0;
            // A span of one word is passed without token bounds.
            let answer = if tokens.len() <= 1 {
                lexicon
                    .inner
                    .lemma_span_with_info(&surface, &[], None, sentence_initial, options)
            } else {
                lexicon.inner.lemma_span_with_info(
                    &surface,
                    &tokens,
                    separators.as_deref(),
                    sentence_initial,
                    options,
                )
            };
            Ok(deliver(
                &answer.lemma,
                None,
                answer.source,
                out,
                out_cap,
                out_len,
                out_source,
            ))
        })
    }
}

fn join_surface(tokens: &[&str], separators: Option<&[&str]>) -> String {
    let width = tokens
        .iter()
        .map(|token| token.len())
        .fold(0usize, usize::saturating_add)
        .saturating_add(separators.map_or_else(
            || tokens.len().saturating_sub(1),
            |gaps| {
                gaps.iter()
                    .map(|gap| gap.len())
                    .fold(0usize, usize::saturating_add)
            },
        ));
    let mut surface = String::with_capacity(width);
    for (index, token) in tokens.iter().enumerate() {
        if index > 0 {
            match separators.and_then(|gaps| gaps.get(index.saturating_sub(1))) {
                Some(gap) => surface.push_str(gap),
                None => surface.push(' '),
            }
        }
        surface.push_str(token);
    }
    surface
}
