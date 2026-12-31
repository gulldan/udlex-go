/* Rust C ABI used by the Go bindings.
 *
 * The caller supplies output buffers. UDLEX_MORE_SPACE returns the required
 * capacity in out_len. Discard partial output and retry with that capacity.
 * Free library-owned udlex_bytes with udlex_bytes_free.
 * Callers must keep buffers disjoint and dictionary files immutable during use.
 * Wait for all readers before closing a lexicon.
 */

#ifndef UDLEX_H
#define UDLEX_H

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

/* Return codes. Errors are negative. */
#define UDLEX_OK 0
#define UDLEX_SAME 1       /* the answer equals the input; nothing is written */
#define UDLEX_MORE_SPACE 2 /* output buffer too small; out_len has the size   */
#define UDLEX_ERR_ARG -1
#define UDLEX_ERR_UTF8 -2
#define UDLEX_ERR_OPEN -3
#define UDLEX_ERR_SURFACE -4
#define UDLEX_ERR_PANIC -6

/* Call flags. */
#define UDLEX_SENTENCE_INITIAL 1
#define UDLEX_PROTECTED 2
#define UDLEX_ENTITY 4

/* The stage that produced a lemma. uint8_t fixes the ABI size; treat an unknown
 * code as an error. */
typedef uint8_t udlex_source;
#define UDLEX_SOURCE_ENTITY ((udlex_source)0)
#define UDLEX_SOURCE_ENTITY_LOWER ((udlex_source)1)
#define UDLEX_SOURCE_EXACT ((udlex_source)2)
#define UDLEX_SOURCE_LOWER ((udlex_source)3)
#define UDLEX_SOURCE_EXACT_LOWER ((udlex_source)4)
#define UDLEX_SOURCE_EXTERNAL ((udlex_source)5)
#define UDLEX_SOURCE_EXTERNAL_LOWER ((udlex_source)6)
#define UDLEX_SOURCE_RULE ((udlex_source)7)
#define UDLEX_SOURCE_IDENTITY ((udlex_source)8)
#define UDLEX_SOURCE_PROTECTED ((udlex_source)9)
#define UDLEX_SOURCE_COMPOSED ((udlex_source)10)
#define UDLEX_SOURCE_PHRASE ((udlex_source)11)
#define UDLEX_SOURCE_USER ((udlex_source)12)
#define UDLEX_SOURCE_USER_LOWER ((udlex_source)13)
#define UDLEX_SOURCE_CONTEXT ((udlex_source)14)

typedef struct udlex_lexicon udlex_lexicon;

/* A buffer owned by the library. */
typedef struct {
  uint8_t *ptr;
  size_t len;
} udlex_bytes;

/* use_entities_lower: do what the dictionary asks for. */
#define UDLEX_PROBE_DEFAULT 2

/* Tables that a lexicon may use. NULL instead of the struct selects the treebank
 * tables, the merged dictionary, guesses, and the lowercase entity retry if the
 * dictionary asks for it. */
typedef struct {
  uint8_t use_entities;
  uint8_t use_entities_lower;
  uint8_t use_exact;
  uint8_t use_lower;
  uint8_t use_exact_lower;
  uint8_t use_external;
  uint8_t use_external_lower;
  uint8_t use_rules;
  uint8_t protected_;
} udlex_options;

const char *udlex_version(void);
void udlex_bytes_free(udlex_bytes bytes);

/* Format constants as one JSON object. */
int32_t udlex_constants_json(udlex_bytes *out, udlex_bytes *err);
uint8_t udlex_format_supported(uint32_t format_version);
int32_t udlex_format_remedy(uint32_t format_version, udlex_bytes *out,
                            udlex_bytes *err);

/* span_case ("transfer", "verbatim") and span_multiword ("identity", "compose",
 * "head") override the dictionary's span rules, for evaluation only. NULL keeps
 * them. */
int32_t udlex_open(const uint8_t *path, size_t path_len,
                   const udlex_options *options, const uint8_t *span_case,
                   size_t span_case_len, const uint8_t *span_multiword,
                   size_t span_multiword_len, udlex_lexicon **out,
                   udlex_bytes *err);

int32_t udlex_load(const uint8_t *bundle, size_t bundle_len,
                   const uint8_t *language, size_t language_len,
                   const udlex_options *options, const uint8_t *span_case,
                   size_t span_case_len, const uint8_t *span_multiword,
                   size_t span_multiword_len, udlex_lexicon **out,
                   udlex_bytes *err);

/* The same with a user dictionary. A missing or damaged user bundle is an error
 * even with use_user == 0, which only turns off lookups in it. A valid one
 * without this language adds nothing. */
int32_t udlex_open_layered(
    const uint8_t *path, size_t path_len, const uint8_t *user_bundle,
    size_t user_bundle_len, uint8_t use_user, const udlex_options *options,
    const uint8_t *span_case, size_t span_case_len,
    const uint8_t *span_multiword, size_t span_multiword_len,
    udlex_lexicon **out, udlex_bytes *err);

int32_t udlex_load_layered(
    const uint8_t *bundle, size_t bundle_len, const uint8_t *language,
    size_t language_len, const uint8_t *user_bundle, size_t user_bundle_len,
    uint8_t use_user, const udlex_options *options, const uint8_t *span_case,
    size_t span_case_len, const uint8_t *span_multiword,
    size_t span_multiword_len, udlex_lexicon **out, udlex_bytes *err);

void udlex_close(udlex_lexicon *lexicon);

int32_t udlex_meta_json(const udlex_lexicon *lexicon, udlex_bytes *out,
                        udlex_bytes *err);
int32_t udlex_languages_json(const uint8_t *bundle, size_t bundle_len,
                             udlex_bytes *out, udlex_bytes *err);

int32_t udlex_lemma(const udlex_lexicon *lexicon, const uint8_t *token,
                    size_t token_len, uint8_t flags, uint8_t *out,
                    size_t out_cap, size_t *out_len, udlex_source *out_source,
                    udlex_bytes *err);

int32_t udlex_knows(const udlex_lexicon *lexicon, const uint8_t *token,
                    size_t token_len, uint8_t flags, uint8_t *out,
                    udlex_bytes *err);

/* Lemmatizes a batch of tokens.
 *
 * Input: data holds the tokens without gaps, offsets has count + 1 bounds.
 * flags is NULL (only the first token starts a sentence) or count flag bytes.
 *
 * Output: out_data holds the lemmas that differ from their tokens, out_offsets
 * their count + 1 bounds. out_same holds count flags; 1 means that the lemma
 * equals its token. out_sources is NULL or receives count source codes. */
int32_t udlex_lemmatize(const udlex_lexicon *lexicon, const uint8_t *data,
                        size_t data_len, const uint32_t *offsets, size_t count,
                        const uint8_t *flags, uint8_t *out_data,
                        size_t out_cap, uint32_t *out_offsets,
                        uint8_t *out_same, udlex_source *out_sources,
                        size_t *out_len, udlex_bytes *err);

/* udlex_lemmatize with hints for ambiguous words. upos_offsets is NULL or count
 * + 1 bounds in upos_data, one UPOS tag per token; an empty tag gives no hint.
 * With neighbours != 0 two words on each side also count, up to the
 * sentence starts in flags. A lemma chosen by a hint has the source
 * UDLEX_SOURCE_CONTEXT. */
int32_t udlex_lemmatize_context(
    const udlex_lexicon *lexicon, const uint8_t *data, size_t data_len,
    const uint32_t *offsets, size_t count, const uint8_t *flags,
    const uint8_t *upos_data, size_t upos_len, const uint32_t *upos_offsets,
    uint8_t neighbours, uint8_t *out_data, size_t out_cap,
    uint32_t *out_offsets, uint8_t *out_same, udlex_source *out_sources,
    size_t *out_len, udlex_bytes *err);

int32_t udlex_lemma_span_text(const udlex_lexicon *lexicon, const uint8_t *text,
                              size_t text_len, uint8_t flags, uint8_t *out,
                              size_t out_cap, size_t *out_len,
                              udlex_source *out_source, udlex_bytes *err);

/* A span given as tokens. With has_separators == 0 the tokens are joined by
 * single spaces; otherwise sep_count must be count - 1. */
int32_t udlex_lemma_span(const udlex_lexicon *lexicon, const uint8_t *data,
                         size_t data_len, const uint32_t *offsets, size_t count,
                         const uint8_t *sep_data, size_t sep_data_len,
                         const uint32_t *sep_offsets, size_t sep_count,
                         uint8_t has_separators, uint8_t flags, uint8_t *out,
                         size_t out_cap, size_t *out_len,
                         udlex_source *out_source,
                         udlex_bytes *err);

#ifdef __cplusplus
}
#endif

#endif /* UDLEX_H */
