#include "json_reader.h"
#include "test_failures.h"
#include <stddef.h>
#include <stdint.h>
#include <string.h>
#define PART(s) ((struct text_part){.bytes = (const uint8_t *)(s), .length = sizeof(s) - 1})
static void expect_text(struct text_part part, const char *want) {
    EXPECT(part.bytes);
    EXPECT(part.length == strlen(want));
    EXPECT(memcmp(part.bytes, want, part.length) == 0);
}
static void expect_missing(struct text_part part) {
    EXPECT(!part.bytes);
    EXPECT(!part.length);
}
static void test_should_read_nested_values(void) {
    struct text_part rest = PART("\t[true,false,null,-0.25E+2,{\"x\":[]}]\r");
    struct text_part value = {0};

    EXPECT(json_value(&rest, 0, &value));

    expect_text(value, "[true,false,null,-0.25E+2,{\"x\":[]}]");
    expect_text(rest, "\r");
}
static void reject_values(const char *const cases[]) {
    for (size_t i = 0; cases[i]; ++i) {
        struct text_part rest = {.bytes = (const uint8_t *)cases[i], .length = strlen(cases[i])};
        struct text_part value = {0};

        EXPECT(!json_value(&rest, 0, &value));
    }
}
static void test_should_reject_bad_numbers(void) {
    const char *const cases[] = {"[01]", "[+1]", "[1.]", "[1e-]", "[NaN]", "[-]", NULL};

    reject_values(cases);
}
static void test_should_reject_bad_members(void) {
    const char *const cases[] = {"[1,]", "{\"x\":1,}", "{x:0}", "{\"x\"0}", "[true false]",
                                 "[}",   "[/*x*/1]",   "[nul]", NULL};

    reject_values(cases);
}
static void test_should_limit_depth(void) {
    uint8_t bytes[131] = {0};

    for (size_t n = 64; n <= 65; ++n) {
        memset(bytes, '[', n);
        bytes[n] = '0';
        memset(bytes + n + 1, ']', n);
        struct text_part rest = {.bytes = bytes, .length = 2 * n + 1};
        struct text_part value = {0};

        EXPECT(json_value(&rest, 0, &value) == (n == 64));
    }
}
static void test_should_reject_bad_strings(void) {
    struct text_part cases[] = {PART("\"\x80\""),
                                PART("\"\\uD800\\uE000\""),
                                PART("\"\\q\""),
                                PART("\"\\u12XZ\""),
                                PART("\"\\uD800\""),
                                PART("\"\\uDC00\""),
                                PART("\"\\uDC00\\uDC00\""),
                                PART("\"\\uD800\\u0041\""),
                                PART("\"\0\""),
                                PART("\"\x1e\""),
                                PART("\"\xc0\x80\""),
                                PART("\"\xed\xa0\x80\""),
                                PART("\"\xf4\x90\x80\x80\""),
                                PART("\"\xe2\x82\"")};

    for (size_t i = 0; i < sizeof cases / sizeof cases[0]; ++i) {
        struct text_part text = {0};

        EXPECT(!json_string(&cases[i], &text));
    }
}
static void test_should_match_unicode_boundaries(void) {
    const struct {
        struct text_part raw;
        struct text_part escaped;
    } cases[] = {
        {.raw = PART("\"\xc2\x80\""), .escaped = PART("\\u0080")},
        {.raw = PART("\"\xdf\xbf\""), .escaped = PART("\\u07FF")},
        {.raw = PART("\"\xe0\xa0\x80\""), .escaped = PART("\\u0800")},
        {.raw = PART("\"\xed\x9f\xbf\""), .escaped = PART("\\uD7FF")},
        {.raw = PART("\"\xee\x80\x80\""), .escaped = PART("\\uE000")},
        {.raw = PART("\"\xef\xbf\xbf\""), .escaped = PART("\\uFFFF")},
        {.raw = PART("\"\xf0\x90\x80\x80\""), .escaped = PART("\\uD800\\uDC00")},
        {.raw = PART("\"\xf4\x8f\xbf\xbf\""), .escaped = PART("\\uDBFF\\uDFFF")},
    };

    for (size_t i = 0; i < sizeof cases / sizeof cases[0]; ++i) {
        struct text_part rest = cases[i].raw;
        struct text_part text = {0};

        EXPECT(json_string(&rest, &text));

        EXPECT(json_equal(cases[i].escaped, text));
    }
}
static void test_should_match_escaped_text(void) {
    EXPECT(json_equal(PART("R\\u0065ceive"), PART("Receive")));
    EXPECT(!json_equal(PART("R\\u0065ceive"), PART("receive")));
    EXPECT(json_equal(PART("\\u0031"), PART("1")));
    EXPECT(!json_equal(PART("1\\u0000"), PART("1")));
    EXPECT(json_equal(PART("\\u00E9"), PART("\xc3\xa9")));
    EXPECT(json_equal(PART("\\u20AC"), PART("\xe2\x82\xac")));
    EXPECT(json_equal(PART("\\uD834\\uDD1E"), PART("\xf0\x9d\x84\x9e")));
    EXPECT(json_equal(PART("1\\u0000"), PART("1\0")));
    EXPECT(!json_equal((struct text_part){0}, PART("")));
    EXPECT(!json_equal(PART("\\q"), PART("q")));
    EXPECT(json_equal(PART("\\\""), PART("\"")));
    EXPECT(json_equal(PART("\\\\"), PART("\\")));
    EXPECT(json_equal(PART("\\/"), PART("/")));
    EXPECT(json_equal(PART("\\b"), PART("\b")));
    EXPECT(json_equal(PART("\\f"), PART("\f")));
    EXPECT(json_equal(PART("\\n"), PART("\n")));
    EXPECT(json_equal(PART("\\r"), PART("\r")));
    EXPECT(json_equal(PART("\\t"), PART("\t")));
}
static void test_should_accept_del(void) {
    struct text_part rest = PART("\"\x7f\"");
    struct text_part text = {0};

    EXPECT(json_string(&rest, &text));

    expect_text(text, "\x7f");
    EXPECT(!rest.length);
}
static void reject_string(struct text_part rest) {
    struct text_part text = PART("old");

    EXPECT(!json_string(&rest, &text));

    expect_missing(rest);
    expect_missing(text);
}
static void test_should_require_opening_quote(void) { reject_string(PART(" \"\"")); }
static void test_should_keep_empty_text(void) {
    struct text_part rest = PART("\"\"");
    struct text_part text = {0};

    EXPECT(json_string(&rest, &text));

    expect_text(text, "");
    EXPECT(!rest.length);
}
static void test_should_stop_after_number(void) {
    struct text_part rest = PART("12x");
    struct text_part value = {0};

    EXPECT(json_value(&rest, 0, &value));

    expect_text(value, "12");
    expect_text(rest, "x");
}
static void test_should_clear_failed_value(void) {
    struct text_part rest = PART("[}");
    struct text_part value = PART("old");

    EXPECT(!json_value(&rest, 0, &value));

    expect_missing(rest);
    expect_missing(value);
}
static void test_should_reject_split_strings(void) {
    struct text_part rest = PART("\"é\\uD834\\uDD1E\"");

    for (size_t i = 0; i < rest.length; ++i) {
        reject_string((struct text_part){.bytes = rest.bytes, .length = i});
    }

    struct text_part text = {0};

    EXPECT(json_string(&rest, &text));

    expect_text(text, "é\\uD834\\uDD1E");
}

int main(void) {
    test_should_read_nested_values();
    test_should_reject_bad_numbers();
    test_should_reject_bad_members();
    test_should_limit_depth();
    test_should_reject_bad_strings();
    test_should_match_unicode_boundaries();
    test_should_match_escaped_text();
    test_should_accept_del();
    test_should_require_opening_quote();
    test_should_keep_empty_text();
    test_should_stop_after_number();
    test_should_clear_failed_value();
    test_should_reject_split_strings();
    return 0;
}
