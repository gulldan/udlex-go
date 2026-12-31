package udlex_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/gulldan/udlex-go"
)

const fixtureBundle = "testdata/smoke-bundle"

func bundle(tb testing.TB) string {
	tb.Helper()
	path := os.Getenv(udlex.BundleVariable)
	if path == "" {
		return fixtureBundle
	}
	if _, err := os.Stat(path); err != nil {
		tb.Fatal(err)
	}
	return path
}

const lemmaKot = "кот"

var (
	loadedMutex sync.Mutex
	loaded      = map[string]*udlex.Lexicon{}
)

// lexicon opens each language once per process.
func lexicon(tb testing.TB, language string) *udlex.Lexicon {
	tb.Helper()
	path := bundle(tb)
	loadedMutex.Lock()
	defer loadedMutex.Unlock()
	if lex, ok := loaded[language]; ok {
		return lex
	}
	lex, err := udlex.Load(path, language)
	if err != nil {
		if path == fixtureBundle && (language == "eng" || language == "rus") {
			tb.Fatalf("synthetic dictionary %s: %v", language, err)
		}
		tb.Skipf("cannot open the %s dictionary: %v", language, err)
	}
	loaded[language] = lex
	return lex
}

// loadRus opens its own Russian lexicon and closes it at the end of the test.
func loadRus(t *testing.T, options ...udlex.Option) *udlex.Lexicon {
	t.Helper()
	lex, err := udlex.Load(bundle(t), "rus", options...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := lex.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return lex
}

func lemmaOf(tb testing.TB, lex *udlex.Lexicon, token string, call ...udlex.Call) string {
	tb.Helper()
	got, err := lex.Lemma(token, call...)
	if err != nil {
		tb.Fatalf("Lemma(%q): %v", token, err)
	}
	return got
}

func infoOf(tb testing.TB, lex *udlex.Lexicon, token string, call ...udlex.Call) udlex.Info {
	tb.Helper()
	got, err := lex.LemmaWithInfo(token, call...)
	if err != nil {
		tb.Fatalf("LemmaWithInfo(%q): %v", token, err)
	}
	return got
}

func lemmasOf(tb testing.TB, lex *udlex.Lexicon, tokens []string, masks ...udlex.Masks) []string {
	tb.Helper()
	got, err := lex.Lemmatize(tokens, masks...)
	if err != nil {
		tb.Fatalf("Lemmatize(%q): %v", tokens, err)
	}
	return got
}

func knowsOf(tb testing.TB, lex *udlex.Lexicon, token string) bool {
	tb.Helper()
	got, err := lex.Knows(token)
	if err != nil {
		tb.Fatalf("Knows(%q): %v", token, err)
	}
	return got
}

func assertCode(tb testing.TB, err error, code udlex.Code, what string) {
	tb.Helper()
	var failure *udlex.Error
	switch {
	case err == nil:
		tb.Fatalf("%s: got no error, want %s", what, code)
	case !errors.As(err, &failure):
		tb.Fatalf("%s: got %v, want *udlex.Error", what, err)
	case failure.Code != code:
		tb.Fatalf("%s: got code %q, want %q (%v)", what, failure.Code, code, err)
	}
}

func TestVersionAndFormat(t *testing.T) {
	manifest, err := os.ReadFile("native/Cargo.toml")
	if err != nil {
		t.Fatal(err)
	}
	constants := udlex.Constants()
	if constants.Version == "" || constants.Version != udlex.Version() {
		t.Fatalf("Constants().Version = %q, Version() = %q", constants.Version, udlex.Version())
	}
	if !strings.Contains(string(manifest), "\nversion = "+strconv.Quote(constants.Version)+"\n") {
		t.Fatalf("engine version %q differs from native/Cargo.toml; rebuild the archive in lib/", constants.Version)
	}
	if constants.FormatVersion == 0 || constants.MinFormatVersion == 0 || constants.FormatRange == "" ||
		constants.Normalization == "" || constants.EntityEncoding == "" || constants.PhraseCodec == "" ||
		len(constants.Sources) == 0 {
		t.Fatalf("empty format constants: %+v", constants)
	}
	if !udlex.FormatSupported(constants.FormatVersion) {
		t.Fatalf("this build does not read format %d, which it writes", constants.FormatVersion)
	}
	if udlex.FormatSupported(constants.MinFormatVersion - 1) {
		t.Fatal("a format below MinFormatVersion is reported as supported")
	}
	if remedy, err := udlex.FormatRemedy(constants.FormatVersion + 100); err != nil || remedy == "" {
		t.Fatalf("FormatRemedy: %q, %v", remedy, err)
	}
}

func TestCodeNames(t *testing.T) {
	for _, code := range []udlex.Code{
		udlex.CodeArg, udlex.CodeUTF8, udlex.CodeOpen, udlex.CodeSurface,
		udlex.CodeEntities, udlex.CodePanic, udlex.CodeClosed, udlex.CodeABI,
	} {
		if strings.HasPrefix(code.String(), "code ") {
			t.Errorf("code %d has no name: %q", code, code)
		}
	}
}

func TestOneWord(t *testing.T) {
	cases := []struct{ language, token, want string }{
		{"rus", "котами", lemmaKot},
		{"ukr", "науковці", "науковець"},
		{"pol", "najlepszego", "dobry"},
		{"ces", "výsledky", "výsledek"},
		{"deu", "Häusern", "Haus"},
		{"eng", "mice", "mouse"},
		{"fra", "chercheurs", "chercheur"},
		{"spa", "investigadores", "investigador"},
		{"ita", "ricercatori", "ricercatore"},
		{"fin", "kirjoissamme", "kirja"},
		{"hun", "könyvekben", "könyv"},
		{"tur", "kitaplarımızda", "kitap"},
		{"kaz", "балаларға", "бала"},
		{"ell", "βιβλίων", "βιβλίο"},
		{"heb", "ספרים", "ספר"},
		{"hin", "किताबों", "किताब"},
		{"kat", "წიგნები", "წიგნი"},
		{"hye", "գիրքը", "գիրք"},
		{"jpn", "読ん", "読む"},
	}
	for _, test := range cases {
		t.Run(test.language, func(t *testing.T) {
			if got := lemmaOf(t, lexicon(t, test.language), test.token); got != test.want {
				t.Fatalf("Lemma(%q) = %q, want %q", test.token, got, test.want)
			}
		})
	}
}

func TestSentence(t *testing.T) {
	cases := []struct {
		language     string
		tokens, want []string
	}{
		{"rus", []string{"Мама", "мыла", "раму"}, []string{"мама", "мыть", "рама"}},
		{
			"ukr",
			[]string{"Науковці", "опублікували", "результати", "нових", "досліджень"},
			[]string{"науковець", "опублікувати", "результат", "новий", "дослідження"},
		},
	}
	for _, test := range cases {
		t.Run(test.language, func(t *testing.T) {
			if got := lemmasOf(t, lexicon(t, test.language), test.tokens); !slices.Equal(got, test.want) {
				t.Fatalf("Lemmatize(%q) = %q, want %q", test.tokens, got, test.want)
			}
		})
	}
}

// 32 times "детей" (10 bytes, lemma of 14) exceed the slack of the output buffer
// and go through UDLEX_MORE_SPACE.
func TestLemmatizeKeepsLengthAndGrowsBuffer(t *testing.T) {
	lex := lexicon(t, "rus")
	for _, size := range []int{0, 1, 2, 7, 64, 513} {
		if got := lemmasOf(t, lex, slices.Repeat([]string{"котами"}, size)); len(got) != size {
			t.Fatalf("%d tokens gave %d lemmas", size, len(got))
		}
	}
	want := lemmaOf(t, lex, "детей")
	if len(want) <= len("детей") {
		t.Skipf("lemma %q is not longer than its token, so the buffer does not grow", want)
	}
	for index, lemma := range lemmasOf(t, lex, slices.Repeat([]string{"детей"}, 32))[1:] {
		if lemma != want {
			t.Fatalf("token %d: got %q, want %q", index+1, lemma, want)
		}
	}
}

// Batch and single calls take different routes and must agree on lemma and source.
func TestBatchAgreesWithSingle(t *testing.T) {
	lex := lexicon(t, "rus")
	tokens := strings.Fields(
		"Сервис деплоит микросервисы в кубернетесе и логирует метрики через " +
			"опентелеметрию а разработчики читают дашборды и мама мыла раму " +
			"котами детей человеку Пушкиным Нижнего Новгорода",
	)
	batch := lemmasOf(t, lex, tokens)
	infos, err := lex.LemmatizeWithInfo(tokens)
	if err != nil {
		t.Fatal(err)
	}
	for index, token := range tokens {
		want := infoOf(t, lex, token, udlex.Call{SentenceInitial: index == 0})
		if batch[index] != want.Lemma || infos[index] != want {
			t.Fatalf("token %q: batch gave %q / %+v, single call %+v", token, batch[index], infos[index], want)
		}
	}
}

func TestInfo(t *testing.T) {
	lex := lexicon(t, "rus")
	cases := map[string]udlex.Info{
		"кот":      {Lemma: "кот", Source: udlex.SourceExact},
		"Пушкиным": {Lemma: "Пушкин", Source: udlex.SourceExact},
		"дашборды": {Lemma: "дашборды", Source: udlex.SourceIdentity},
	}
	if bundle(t) != fixtureBundle {
		cases["логирует"] = udlex.Info{Lemma: "логировать", Source: udlex.SourceRule}
	}
	for token, want := range cases {
		if got := infoOf(t, lex, token); got != want {
			t.Errorf("LemmaWithInfo(%q) = %+v, want %+v", token, got, want)
		}
	}
	if got := infoOf(t, lex, "котами", udlex.Call{Protected: true}); got !=
		(udlex.Info{Lemma: "котами", Source: udlex.SourceProtected}) {
		t.Errorf("protected token: %+v", got)
	}
	if !knowsOf(t, lex, "котами") || knowsOf(t, lex, "дашборды") {
		t.Error("Knows: want true for котами and false for дашборды")
	}
}

func TestSourceContract(t *testing.T) {
	cases := []struct {
		name              string
		lemmatized, known bool
	}{
		{"entity", true, true},
		{"entity_lower", true, true},
		{"exact", true, true},
		{"lower", true, true},
		{"exact_lower", true, true},
		{"external", true, true},
		{"external_lower", true, true},
		{"rule", true, false},
		{"identity", false, false},
		{"protected", false, false},
		{"composed", true, false},
		{"phrase", true, false},
		{"user", true, true},
		{"user_lower", true, true},
		{"context", true, true},
	}
	if len(cases) != int(udlex.SourceContext)+1 {
		t.Fatalf("the table covers %d of %d codes", len(cases), udlex.SourceContext+1)
	}
	for code, test := range cases {
		source := udlex.Source(code)
		if !source.IsValid() || source.String() != test.name ||
			source.IsLemmatized() != test.lemmatized || source.IsKnown() != test.known {
			t.Errorf("code %d: %s valid=%v lemmatized=%v known=%v, want %+v",
				code, source, source.IsValid(), source.IsLemmatized(), source.IsKnown(), test)
		}
	}
	unknown := udlex.Source(255)
	if unknown.IsValid() || unknown.String() != "source(255)" || unknown.IsKnown() || unknown.IsLemmatized() {
		t.Fatalf("an unknown source must report nothing as known: %s", unknown)
	}
}

func userBundleFixture(t *testing.T, name string) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLayeredUserDictionaryContract(t *testing.T) {
	userBundle := userBundleFixture(t, "user-bundle")
	lex := loadRus(t, udlex.WithUserDictionary(userBundle))

	identity := infoOf(t, lex, "котами")
	if identity != (udlex.Info{Lemma: "котами", Source: udlex.SourceUser}) {
		t.Fatalf("identity override = %+v", identity)
	}
	if !identity.Source.IsKnown() || !knowsOf(t, lex, "котами") {
		t.Fatal("an identity override must count as known")
	}
	if lower := infoOf(t, lex, "ДАШБОРДЫ"); lower != (udlex.Info{Lemma: "ручнойдашборд", Source: udlex.SourceUserLower}) {
		t.Fatalf("lower override = %+v", lower)
	}
	if protected := infoOf(t, lex, "котами", udlex.Call{Protected: true}); protected.Source != udlex.SourceProtected {
		t.Fatalf("a protected token reached the user dictionary: %+v", protected)
	}
	if entity := infoOf(t, lex, "котами", udlex.Call{Entity: true}); entity.Source == udlex.SourceUser ||
		entity.Source == udlex.SourceUserLower {
		t.Fatalf("an entity call reached the user dictionary: %+v", entity)
	}

	infos, err := lex.LemmatizeWithInfo([]string{"котами", "ДАШБОРДЫ"})
	if err != nil {
		t.Fatal(err)
	}
	want := []udlex.Info{
		{Lemma: "котами", Source: udlex.SourceUser},
		{Lemma: "ручнойдашборд", Source: udlex.SourceUserLower},
	}
	if !slices.Equal(infos, want) {
		t.Fatalf("batch sources = %+v, want %+v", infos, want)
	}

	meta, baseMeta := lex.Meta(), lexicon(t, "rus").Meta()
	if !meta.HasUserDictionary || meta.UserEntries != 2 || meta.UserGeneration == nil {
		t.Fatalf("incomplete user dictionary metadata: %+v", meta)
	}
	if meta.Accuracy != nil || meta.Baseline != nil || meta.IsUseful != nil {
		t.Fatalf("scores of the base dictionary shown for changed answers: %+v", meta)
	}
	if !reflect.DeepEqual(meta.BaseAccuracy, baseMeta.Accuracy) ||
		!reflect.DeepEqual(meta.BaseBaseline, baseMeta.Baseline) ||
		!reflect.DeepEqual(meta.BaseIsUseful, baseMeta.IsUseful) {
		t.Fatalf("base scores changed: with user dictionary %+v, without %+v", meta, baseMeta)
	}

	disabled := loadRus(t, udlex.WithUserDictionary(userBundle), udlex.WithoutUserDictionary())
	if got := infoOf(t, disabled, "котами"); got.Source == udlex.SourceUser || got.Source == udlex.SourceUserLower {
		t.Fatalf("WithoutUserDictionary still looks up overrides: %+v", got)
	}
	if !disabled.Meta().HasUserDictionary {
		t.Fatal("WithoutUserDictionary hides the user dictionary from Meta")
	}
}

func TestLayeredOpenAndFailClosedRoots(t *testing.T) {
	lex, err := udlex.Open(
		filepath.Join(bundle(t), lexicon(t, "rus").Meta().Name),
		udlex.WithUserDictionary(userBundleFixture(t, "user-bundle")),
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := infoOf(t, lex, "котами"); got.Source != udlex.SourceUser {
		t.Fatalf("Open with a user dictionary: %+v", got)
	}
	if err = lex.Close(); err != nil {
		t.Fatal(err)
	}

	write := func(path, content string) {
		t.Helper()
		if failure := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(content), 0o600)); failure != nil {
			t.Fatal(failure)
		}
	}
	const header = "{\"schema\":\"udlex-user-dictionary/v1\"}\n"
	corrupt, empty := t.TempDir(), t.TempDir()
	write(filepath.Join(corrupt, "user-bundle.json"), header)
	write(filepath.Join(corrupt, "rus", "current"), "u00000000000000000000000000000000\n")
	write(filepath.Join(empty, "user-bundle.json"), header)

	_, err = udlex.Load(bundle(t), "rus", udlex.WithUserDictionary(filepath.Join(t.TempDir(), "missing")))
	assertCode(t, err, udlex.CodeOpen, "missing user bundle")
	_, err = udlex.Load(bundle(t), "rus", udlex.WithUserDictionary(corrupt), udlex.WithoutUserDictionary())
	assertCode(t, err, udlex.CodeOpen, "damaged user bundle with lookups off")

	if loadRus(t, udlex.WithUserDictionary(empty)).Meta().HasUserDictionary {
		t.Fatal("a user bundle without rus is reported as active")
	}
	emptyMeta := loadRus(t, udlex.WithUserDictionary(userBundleFixture(t, "empty-user-bundle"))).Meta()
	if emptyMeta.HasUserDictionary || emptyMeta.UserEntries != 0 || emptyMeta.UserGeneration == nil {
		t.Fatalf("an empty user dictionary must be visible but inactive: %+v", emptyMeta)
	}
	if !reflect.DeepEqual(emptyMeta.Accuracy, emptyMeta.BaseAccuracy) ||
		!reflect.DeepEqual(emptyMeta.Baseline, emptyMeta.BaseBaseline) ||
		!reflect.DeepEqual(emptyMeta.IsUseful, emptyMeta.BaseIsUseful) {
		t.Fatalf("an empty user dictionary hides the base scores: %+v", emptyMeta)
	}
}

func TestMasks(t *testing.T) {
	lex := lexicon(t, "rus")
	got := lemmasOf(t, lex, []string{"в", "Нью-Йорке", "ACME"}, udlex.Masks{
		Entities:  []bool{false, true, false},
		Protected: []bool{false, false, true},
	})
	if want := []string{"в", "Нью-Йорк", "ACME"}; !slices.Equal(got, want) {
		t.Fatalf("with masks: got %q, want %q", got, want)
	}
	// A mask of the wrong length is refused, not cut.
	for _, mask := range []udlex.Masks{
		{Protected: []bool{true}},
		{Entities: []bool{true, false, true}},
		{SentenceInitial: []bool{}},
	} {
		_, err := lex.Lemmatize([]string{"а", "б"}, mask)
		assertCode(t, err, udlex.CodeArg, "Lemmatize with a wrong mask length")
		_, err = lex.LemmatizeWithInfo([]string{"а", "б"}, mask)
		assertCode(t, err, udlex.CodeArg, "LemmatizeWithInfo with a wrong mask length")
	}
}

func TestSentenceMask(t *testing.T) {
	got := lemmasOf(t, lexicon(t, "rus"), []string{"Мама", "мыла", "раму", "Кот", "спал"},
		udlex.Masks{SentenceInitial: []bool{true, false, false, true, false}})
	if want := []string{"мама", "мыть", "рама", "кот", "спать"}; !slices.Equal(got, want) {
		t.Fatalf("with a sentence mask: got %q, want %q", got, want)
	}
}

func TestDamagedEntitiesFailLoad(t *testing.T) {
	damaged := t.TempDir()
	if err := os.CopyFS(damaged, os.DirFS(fixtureBundle)); err != nil {
		t.Fatal(err)
	}
	tables, err := filepath.Glob(filepath.Join(damaged, "ru_sample", ".generations", "*", "entities.da"))
	if err != nil || len(tables) != 1 {
		t.Fatalf("entity tables: %q, %v", tables, err)
	}
	table, err := os.ReadFile(tables[0])
	if err != nil {
		t.Fatal(err)
	}
	table[len(table)/2] ^= 1
	if err := os.WriteFile(tables[0], table, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = udlex.Load(damaged, "rus")
	assertCode(t, err, udlex.CodeOpen, "Load with a damaged entity table")
	t.Setenv(udlex.BundleVariable, damaged)
	if _, installedErr := udlex.LoadInstalled("rus"); installedErr == nil || installedErr.Error() != err.Error() {
		t.Fatalf("LoadInstalled = %v, want the cause from Load: %v", installedErr, err)
	}
}

// A hint changes only answers for which the dictionary has learned one.
func TestLemmatizeContext(t *testing.T) {
	lex := lexicon(t, "rus")
	tokens := []string{"Мама", "мыла", "раму", "в", "Нью-Йорке"}
	masks := udlex.Masks{Entities: []bool{false, false, false, false, true}}
	plain, err := lex.LemmatizeWithInfo(tokens, masks)
	if err != nil {
		t.Fatal(err)
	}
	upos := []string{"NOUN", "VERB", "NOUN", "ADP", "PROPN"}
	got, err := lex.LemmatizeContextWithInfo(tokens, upos, true, masks)
	if err != nil {
		t.Fatal(err)
	}
	for index, info := range got {
		if info != plain[index] && info.Source != udlex.SourceContext {
			t.Fatalf("%q: got %+v, without context %+v", tokens[index], info, plain[index])
		}
	}
	if got, err = lex.LemmatizeContextWithInfo(tokens, nil, false, masks); err != nil || !slices.Equal(got, plain) {
		t.Fatalf("without hints: got %+v (%v), want %+v", got, err, plain)
	}
	lemmas, err := lex.LemmatizeContext(tokens, nil, false)
	if want := lemmasOf(t, lex, tokens); err != nil || !slices.Equal(lemmas, want) {
		t.Fatalf("without context: got %q (%v), want %q", lemmas, err, want)
	}
	for _, tags := range [][]string{upos[:2], {}} {
		_, err = lex.LemmatizeContext(tokens, tags, false)
		assertCode(t, err, udlex.CodeArg, "LemmatizeContext")
		_, err = lex.LemmatizeContextWithInfo(tokens, tags, false)
		assertCode(t, err, udlex.CodeArg, "LemmatizeContextWithInfo")
	}
}

func TestSecondOptionStructIsError(t *testing.T) {
	lex := lexicon(t, "rus")
	two := []udlex.Call{{SentenceInitial: true}, {Protected: true}}
	twoSpans := []udlex.Span{{}, {Protected: true}}

	_, err := lex.Lemma("котами", two...)
	assertCode(t, err, udlex.CodeArg, "Lemma")
	_, err = lex.LemmaWithInfo("котами", two...)
	assertCode(t, err, udlex.CodeArg, "LemmaWithInfo")
	_, err = lex.Knows("котами", two...)
	assertCode(t, err, udlex.CodeArg, "Knows")
	_, err = lex.LemmaSpanText("Нижнего Новгорода", twoSpans...)
	assertCode(t, err, udlex.CodeArg, "LemmaSpanText")
	_, err = lex.LemmaSpan([]string{"Нижнего", "Новгорода"}, 0, 2, twoSpans...)
	assertCode(t, err, udlex.CodeArg, "LemmaSpan")
	_, err = lex.Lemmatize([]string{"котами"}, udlex.Masks{}, udlex.Masks{})
	assertCode(t, err, udlex.CodeArg, "Lemmatize")
}

func TestSpanText(t *testing.T) {
	lex := lexicon(t, "rus")
	for text, want := range map[string]string{
		"Ленинградской области":                     "Ленинградская область",
		"Нижнего Новгорода":                         "Нижний Новгород",
		"Московского государственного университета": "Московский государственный университет",
		// An unknown span keeps its bytes, including double spaces, tabs and NBSP.
		"Зюзюкин  Кабанчиковский":     "Зюзюкин  Кабанчиковский",
		"Зюзюкин\tКабанчиковский":     "Зюзюкин\tКабанчиковский",
		"Зюзюкин\u00a0Кабанчиковский": "Зюзюкин\u00a0Кабанчиковский",
	} {
		if got, err := lex.LemmaSpanText(text); err != nil || got != want {
			t.Errorf("LemmaSpanText(%q) = %q (%v), want %q", text, got, err, want)
		}
	}
	for _, text := range []string{"", " ", "\t", " Москва", "Москва "} {
		_, err := lex.LemmaSpanText(text)
		assertCode(t, err, udlex.CodeSurface, strconv.Quote(text))
	}
	_, err := lex.LemmaSpanText("Нижнего Новгорода", udlex.Span{Separators: []string{" "}})
	assertCode(t, err, udlex.CodeArg, "Separators in LemmaSpanText")
}

// Both answers equal their input, but one is a stored name and the other is
// composed word by word. Only Source tells them apart.
func TestUnchangedSpanSource(t *testing.T) {
	lex := lexicon(t, "rus")
	for _, want := range []udlex.Info{
		{Lemma: "Северного потока", Source: udlex.SourceEntity},
		{Lemma: "щзхъ йцукен", Source: udlex.SourceComposed},
	} {
		if got, err := lex.LemmaSpanTextWithInfo(want.Lemma); err != nil || got != want {
			t.Errorf("LemmaSpanTextWithInfo(%q) = %+v (%v), want %+v", want.Lemma, got, err, want)
		}
	}
}

func TestSpanTokens(t *testing.T) {
	rus := lexicon(t, "rus")
	cases := []struct {
		lex        *udlex.Lexicon
		tokens     []string
		start, end int
		span       []udlex.Span
		want       string
	}{
		{rus, []string{"поехал", "в", "Нижний", "Новгород"}, 2, 4, nil, "Нижний Новгород"},
		{rus, []string{"Нью", "Йорка"}, 0, 2, []udlex.Span{{Separators: []string{"-"}}}, "Нью-Йорк"},
	}
	for _, test := range cases {
		if got, err := test.lex.LemmaSpan(test.tokens, test.start, test.end, test.span...); err != nil || got != test.want {
			t.Errorf("LemmaSpan(%q) = %q (%v), want %q", test.tokens, got, err, test.want)
		}
	}
	if bundle(t) != fixtureBundle {
		t.Run("pol", func(t *testing.T) {
			lex := lexicon(t, "pol")
			got, err := lex.LemmaSpan([]string{"studiował", "na", "Uniwersytecie", "Warszawskim"}, 2, 4)
			if err != nil || got != "Uniwersytet Warszawski" {
				t.Errorf("LemmaSpan = %q (%v)", got, err)
			}
		})
	}
	info, err := rus.LemmaSpanWithInfo([]string{"Нижнего", "Новгорода"}, 0, 2)
	if err != nil || info != (udlex.Info{Lemma: "Нижний Новгород", Source: udlex.SourceEntity}) {
		t.Fatalf("span source: %+v (%v)", info, err)
	}

	for _, bad := range []struct {
		start, end int
		span       udlex.Span
	}{
		{1, 1, udlex.Span{}},
		{2, 1, udlex.Span{}},
		{0, 5, udlex.Span{}},
		{-1, 2, udlex.Span{}},
		{0, 2, udlex.Span{Separators: []string{" ", " "}}},
	} {
		_, err := rus.LemmaSpan([]string{"а", "б"}, bad.start, bad.end, bad.span)
		assertCode(t, err, udlex.CodeArg, "invalid span")
	}
}

func TestInvalidUTF8IsError(t *testing.T) {
	lex := lexicon(t, "rus")
	broken := string([]byte{0xff, 0xfe})
	for name, call := range map[string]func() error{
		"Lemma":             func() error { _, err := lex.Lemma(broken); return err },
		"Lemmatize":         func() error { _, err := lex.Lemmatize([]string{"Мама", broken, "раму"}); return err },
		"LemmatizeWithInfo": func() error { _, err := lex.LemmatizeWithInfo([]string{broken}); return err },
		"Knows":             func() error { _, err := lex.Knows(broken); return err },
		"LemmaSpanText":     func() error { _, err := lex.LemmaSpanText(broken); return err },
		"LemmaSpan":         func() error { _, err := lex.LemmaSpan([]string{broken}, 0, 1); return err },
	} {
		assertCode(t, call(), udlex.CodeUTF8, name)
	}
}

func TestLoadAndOpen(t *testing.T) {
	_, err := udlex.Load(bundle(t), "zzz")
	assertCode(t, err, udlex.CodeOpen, "Load(zzz)")

	lex := lexicon(t, "rus")
	direct, err := udlex.Open(filepath.Join(bundle(t), lex.Meta().Name))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer direct.Close()
	if lemmaOf(t, direct, "котами") != lemmaOf(t, lex, "котами") {
		t.Fatal("Open and Load give different answers")
	}
}

func TestLoadInstalled(t *testing.T) {
	path := bundle(t)
	t.Setenv(udlex.BundleVariable, "")
	if got := udlex.BundlePath(); got != udlex.DefaultBundle {
		t.Fatalf("BundlePath() without the variable = %q", got)
	}

	t.Setenv(udlex.BundleVariable, path)
	if got := udlex.BundlePath(); got != path {
		t.Fatalf("BundlePath() = %q", got)
	}
	lex, err := udlex.LoadInstalled("rus")
	if err != nil {
		t.Fatal(err)
	}
	defer lex.Close()
	if got := lemmaOf(t, lex, "котами"); got != lemmaKot {
		t.Fatalf("installed dictionary: got %q", got)
	}
	if languages, listErr := udlex.SupportedLanguages(); listErr != nil || len(languages) == 0 {
		t.Fatalf("SupportedLanguages(): %d languages, %v", len(languages), listErr)
	}

	_, err = udlex.LoadInstalled("ru")
	if err == nil || !strings.Contains(err.Error(), "did you mean rus?") ||
		!strings.Contains(err.Error(), udlex.BundleVariable+"=") {
		t.Fatalf("LoadInstalled(ru): %v", err)
	}
	empty := t.TempDir()
	t.Setenv(udlex.BundleVariable, empty)
	var cause *udlex.Error
	if _, err := udlex.Load(empty, "rus"); !errors.As(err, &cause) {
		t.Fatalf("Load from an empty directory: %v", err)
	}
	if _, err := udlex.LoadInstalled("rus"); err == nil || !strings.Contains(err.Error(), "unpack a dictionary archive") ||
		!strings.Contains(err.Error(), cause.Message) {
		t.Fatalf("LoadInstalled from an empty directory: %v", err)
	}
}

func TestMeta(t *testing.T) {
	meta := lexicon(t, "rus").Meta()
	if meta.ISO6393 != "rus" || meta.Name == "" || meta.Language == "" ||
		meta.Entries == 0 || meta.TrainingTokens == 0 ||
		meta.FormatVersion == 0 || meta.Normalization == "" ||
		meta.EffectiveSpanCase == "" || meta.EffectiveSpanMultiword == "" {
		t.Fatalf("incomplete metadata: %+v", meta)
	}
}

func TestSpanConventionOverride(t *testing.T) {
	meta := loadRus(t,
		udlex.WithSpanCase(udlex.SpanCaseVerbatim),
		udlex.WithSpanMultiword(udlex.SpanMultiwordCompose)).Meta()
	if meta.EffectiveSpanCase != udlex.SpanCaseVerbatim || meta.EffectiveSpanMultiword != udlex.SpanMultiwordCompose {
		t.Fatalf("span rules not applied: %q %q", meta.EffectiveSpanCase, meta.EffectiveSpanMultiword)
	}
	_, err := udlex.Load(bundle(t), "rus", udlex.WithSpanCase("sideways"))
	assertCode(t, err, udlex.CodeArg, "unknown span rule")
}

func TestLanguagesCatalog(t *testing.T) {
	languages, err := udlex.Languages(bundle(t))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.IsSortedFunc(languages, func(a, b udlex.Language) int { return strings.Compare(a.ISO6393, b.ISO6393) }) {
		t.Fatal("languages are not sorted")
	}
	index := slices.IndexFunc(languages, func(language udlex.Language) bool { return language.ISO6393 == "rus" })
	if index < 0 || languages[index].Lexicon == "" || languages[index].Name == "" {
		t.Fatalf("rus is missing or incomplete: %d", index)
	}
	if _, err := udlex.Languages(filepath.Join(bundle(t), "missing")); err == nil {
		t.Fatal("Languages read a missing directory")
	}
}

func TestGainNeedsBothSides(t *testing.T) {
	accuracy := 0.9
	if _, measured := (udlex.Language{Accuracy: &accuracy}).Gain(); measured {
		t.Fatal("Gain() without a baseline must report false")
	}
}

func TestProbeOptions(t *testing.T) {
	// Only a suffix rule knows "логирует".
	withoutRules := loadRus(t, udlex.WithoutRules())
	if got := lemmaOf(t, withoutRules, "логирует"); got != "логирует" {
		t.Fatalf("without rules: got %q", got)
	}
	if probes := withoutRules.Probes(); !probes.UseExact || probes.UseRules {
		t.Fatalf("wrong probes: %+v", probes)
	}
	if got := lemmaOf(t, loadRus(t, udlex.AlwaysProtected()), "котами"); got != "котами" {
		t.Fatalf("AlwaysProtected: got %q", got)
	}

	byDefault := loadRus(t)
	if meta := byDefault.Meta(); meta.EffectiveEntitiesLower != meta.EntityLower || byDefault.Probes().UseEntitiesLower {
		t.Fatalf("the lowercase retry must follow the dictionary for spans only: %+v", meta)
	}
	if !loadRus(t, udlex.WithEntitiesLower()).Meta().EffectiveEntitiesLower {
		t.Fatal("WithEntitiesLower did not turn on the retry")
	}
}

func TestClosedLexiconReturnsErrClosed(t *testing.T) {
	lex, err := udlex.Load(bundle(t), "rus")
	if err != nil {
		t.Fatal(err)
	}
	if err := lex.Close(); err != nil {
		t.Fatal(err)
	}
	if err := lex.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}

	span := []string{"Нижнего", "Новгорода"}
	calls := map[string]func() error{
		"Lemma":                 func() error { _, err := lex.Lemma("котами"); return err },
		"LemmaWithInfo":         func() error { _, err := lex.LemmaWithInfo("котами"); return err },
		"Knows":                 func() error { _, err := lex.Knows("котами"); return err },
		"Lemmatize":             func() error { _, err := lex.Lemmatize([]string{"котами"}); return err },
		"LemmatizeWithInfo":     func() error { _, err := lex.LemmatizeWithInfo([]string{"котами"}); return err },
		"LemmaSpanText":         func() error { _, err := lex.LemmaSpanText("Нижнего Новгорода"); return err },
		"LemmaSpanTextWithInfo": func() error { _, err := lex.LemmaSpanTextWithInfo("Нижнего Новгорода"); return err },
		"LemmaSpan":             func() error { _, err := lex.LemmaSpan(span, 0, 2); return err },
		"LemmaSpanWithInfo":     func() error { _, err := lex.LemmaSpanWithInfo(span, 0, 2); return err },
		"EnsureEntities":        lex.EnsureEntities,
	}
	for name, call := range calls {
		err := call()
		if !errors.Is(err, udlex.ErrClosed) {
			t.Errorf("%s after Close: got %v, want ErrClosed", name, err)
		}
		assertCode(t, err, udlex.CodeClosed, name)
	}
	if lex.EntitiesReady() {
		t.Error("EntitiesReady() = true after Close")
	}
}

// Run with -race: it also covers the buffer pool.
func TestConcurrentUse(t *testing.T) {
	probes := []struct{ language, token, want string }{
		{"rus", "котами", lemmaKot},
		{"eng", "mice", "mouse"},
		{"ukr", "науковці", "науковець"},
		{"pol", "najlepszego", "dobry"},
		{"fin", "kirjoissamme", "kirja"},
		{"deu", "Häusern", "Haus"},
	}
	if bundle(t) == fixtureBundle {
		probes = probes[:2]
	}
	lexicons := make([]*udlex.Lexicon, len(probes))
	for index, probe := range probes {
		lexicons[index] = lexicon(t, probe.language)
	}
	rus := lexicons[0]
	tokens := strings.Fields("Мама мыла раму котами Пушкиным логирует дашборды детей")
	want := lemmasOf(t, rus, tokens)

	var group sync.WaitGroup
	for worker := range 24 {
		group.Add(1)
		go func() {
			defer group.Done()
			for round := range 40 {
				index := (worker + round) % len(probes)
				probe, lex := probes[index], lexicons[index]
				if got, err := lex.Lemma(probe.token); err != nil || got != probe.want {
					t.Errorf("goroutine %d, %s: got %q (%v), want %q", worker, probe.language, got, err, probe.want)
					return
				}
				if got, err := rus.Lemmatize(tokens); err != nil || !slices.Equal(got, want) {
					t.Errorf("goroutine %d: got %q (%v), want %q", worker, got, err, want)
					return
				}
				if _, err := rus.LemmaSpanText("Нижнего Новгорода"); err != nil {
					t.Errorf("goroutine %d: %v", worker, err)
					return
				}
			}
		}()
	}
	group.Wait()
}

func TestLemmatizeInto(t *testing.T) {
	lex := lexicon(t, "rus")
	dst := make([]string, 0, 8)
	for _, tokens := range [][]string{
		{"Мама", "мыла", "раму"},
		{"котами"},
		{},
		{"Мама", "мыла", "раму", "котами", "детей"},
	} {
		var err error
		if dst, err = lex.LemmatizeInto(dst, tokens); err != nil {
			t.Fatal(err)
		}
		if len(dst) != len(tokens) {
			t.Fatalf("%d tokens gave %d lemmas", len(tokens), len(dst))
		}
		for index, token := range tokens {
			if want := lemmaOf(t, lex, token, udlex.Call{SentenceInitial: index == 0}); dst[index] != want {
				t.Fatalf("token %q: got %q, want %q", token, dst[index], want)
			}
		}
	}
	// On error neither the content nor the array of dst changes.
	for _, capacity := range []int{1, 8} {
		dst := make([]string, 1, capacity)
		dst[0] = "unchanged"
		got, err := lex.LemmatizeInto(dst, []string{"котами", string([]byte{0xff})})
		assertCode(t, err, udlex.CodeUTF8, "LemmatizeInto")
		if len(got) != 1 || got[0] != "unchanged" || cap(got) != cap(dst) || &got[0] != &dst[0] {
			t.Fatalf("capacity %d: dst changed after an error: %q", capacity, got)
		}
	}
}

// An empty string is a valid token.
func TestEmptyTokens(t *testing.T) {
	lex := lexicon(t, "rus")
	if got := lemmaOf(t, lex, ""); got != "" {
		t.Fatalf("empty token: got %q", got)
	}
	if got := lemmasOf(t, lex, []string{"", "мыла", ""}); !slices.Equal(got, []string{"", "мыть", ""}) {
		t.Fatalf("batch with empty tokens: got %q", got)
	}
	if got := lemmasOf(t, lex, []string{"", "", ""}); !slices.Equal(got, []string{"", "", ""}) {
		t.Fatalf("batch of empty tokens: got %q", got)
	}
}

// The cleanup of a lexicon that was never closed must not affect others.
func TestForgottenCloseIsCollected(t *testing.T) {
	func() {
		lex, err := udlex.Load(bundle(t), "rus")
		if err != nil {
			t.Fatal(err)
		}
		if lemmaOf(t, lex, "котами") != lemmaKot {
			t.Fatal("wrong lemma before the cleanup")
		}
	}()
	for range 3 {
		runtime.GC()
	}
	runtime.Gosched()
	if lemmaOf(t, lexicon(t, "rus"), "котами") != lemmaKot {
		t.Fatal("wrong lemma after the cleanup of another lexicon")
	}
}

func TestAppendLemmatized(t *testing.T) {
	lex := lexicon(t, "rus")
	tokens := []string{"Мама", "мыла", "раму"}
	cases := []struct {
		dst  string
		gaps []string
		want string
	}{
		{"", []string{"  ", " ", ", а потом\t", ".\n"}, "  мама мыть, а потом\tрама.\n"},
		{"", nil, "мама мыть рама"},
		{"вот: ", nil, "вот: мама мыть рама"},
	}
	for _, test := range cases {
		if got, err := lex.AppendLemmatized([]byte(test.dst), tokens, test.gaps); err != nil || string(got) != test.want {
			t.Errorf("AppendLemmatized(%q, %q) = %q (%v), want %q", test.dst, test.gaps, got, err, test.want)
		}
	}

	long := strings.Fields("Сервис деплоит микросервисы в кубернетесе и логирует метрики " +
		"через опентелеметрию а разработчики читают дашборды детей")
	got, err := lex.AppendLemmatized(nil, long, nil)
	if want := strings.Join(lemmasOf(t, lex, long), " "); err != nil || string(got) != want {
		t.Fatalf("AppendLemmatized = %q (%v), Lemmatize gave %q", got, err, want)
	}

	_, err = lex.AppendLemmatized(nil, []string{"а", "б"}, []string{" "})
	assertCode(t, err, udlex.CodeArg, "AppendLemmatized with a wrong number of gaps")
}

func TestAllocations(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector allocates")
	}
	lex := lexicon(t, "rus")
	allocs := func(call func() error) float64 {
		return testing.AllocsPerRun(200, func() {
			if err := call(); err != nil {
				t.Fatal(err)
			}
		})
	}

	text := strings.Fields(strings.Repeat("Вчера вечером научные сотрудники института опубликовали "+
		"результаты новых исследований о климате северных областей ", 4))
	out := make([]byte, 0, 4096)
	if got := allocs(func() (err error) { out, err = lex.AppendLemmatized(out[:0], text, nil); return err }); got != 0 {
		t.Errorf("AppendLemmatized: %.1f allocations, want 0", got)
	}

	// Only a lemma that differs from its token is allocated.
	for token, want := range map[string]float64{"дашборды": 0, lemmaKot: 0, "котами": 1} {
		if got := allocs(func() error { _, err := lex.Lemma(token); return err }); got != want {
			t.Errorf("Lemma(%q): %.1f allocations, want %.0f", token, got, want)
		}
	}
	if got := allocs(func() error { _, err := lex.Knows("котами"); return err }); got != 0 {
		t.Errorf("Knows: %.1f allocations, want 0", got)
	}

	tokens := strings.Fields("Мама мыла раму котами и дашборды")
	changed := 0
	for index, lemma := range lemmasOf(t, lex, tokens) {
		if lemma != tokens[index] {
			changed++
		}
	}
	dst := make([]string, len(tokens))
	if got := allocs(func() (err error) { dst, err = lex.LemmatizeInto(dst, tokens); return err }); int(got) != changed {
		t.Errorf("LemmatizeInto: %.1f allocations for %d changed lemmas", got, changed)
	}
}
