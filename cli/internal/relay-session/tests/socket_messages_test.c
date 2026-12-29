#include "socket_messages.h"
#include "test_failures.h"
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <string.h>

struct event {
    enum socket_result result;
    size_t end;
    size_t length;
    uint16_t code;
    const char *fault;
};
struct socket_vector {
    const uint8_t *wire;
    size_t size;
    struct event events[4];
    size_t count;
    size_t cut;
    bool bytewise;
};

static void expect_chunk(struct socket_chunk got, struct event want, const uint8_t *wire,
                         size_t start) {
    EXPECT(got.result == want.result);
    EXPECT(got.consumed == want.end - start);
    EXPECT(got.length == want.length);
    EXPECT(got.close_code == want.code);
    EXPECT(want.fault ? got.fault && !strcmp(got.fault, want.fault) : !got.fault);
    const uint8_t *body = wire + want.end - want.length;
    if (want.result == SOCKET_DATA)
        EXPECT(got.bytes == body);
    if (want.length)
        EXPECT(got.bytes && !memcmp(got.bytes, body, want.length));
    else
        EXPECT(!got.bytes);
}

static size_t chunk_limit(const struct socket_vector *vector, size_t pos) {
    if (vector->bytewise)
        return pos + 1;
    return pos < vector->cut ? vector->cut : vector->size;
}

static void run_vector(const struct socket_vector *vector) {
    struct socket_reader reader = {0};
    size_t index = 0;
    size_t pos = 0;
    expect_chunk(socket_reader_next(&reader, NULL, 0), (struct event){0}, vector->wire, 0);
    while (pos < vector->size) {
        EXPECT(index < vector->count);
        size_t limit = chunk_limit(vector, pos);
        struct event want = vector->events[index];
        if (want.result == SOCKET_DATA && pos > want.end - want.length)
            want.length = want.end - pos;
        if (limit >= want.end)
            index++;
        else if (want.result == SOCKET_DATA && limit > want.end - want.length) {
            want.length -= want.end - limit;
            want.end = limit;
        } else
            want = (struct event){.end = limit};
        struct socket_chunk got = socket_reader_next(&reader, vector->wire + pos, limit - pos);
        expect_chunk(got, want, vector->wire, pos);
        pos += got.consumed;
        if (got.result == SOCKET_CLOSE || got.result == SOCKET_BROKEN)
            break;
    }
    EXPECT(index == vector->count);
}

static void every_cut(struct socket_vector vector) {
    for (vector.cut = 0; vector.cut < vector.size; vector.cut++)
        run_vector(&vector);
    vector.bytewise = true;
    run_vector(&vector);
}

static void broken(const uint8_t *wire, size_t size, size_t end, uint16_t code, const char *fault) {
    run_vector(
        &(struct socket_vector){wire, size, {{SOCKET_BROKEN, end, 0, code, fault}}, 1, 0, false});
}

static void test_should_resume_partial_headers(void) {
    const uint8_t wire[] = {0x81, 1, 0x61};

    every_cut((struct socket_vector){wire, 3, {{SOCKET_DATA, 3, 1, 0, NULL}}, 1, 0, false});
}

static const struct {
    size_t size;
    size_t width;
    uint8_t header[10];
} lengths[] = {{125, 2, {0x81, 125}},
               {126, 4, {0x81, 126, 0, 126}},
               {65535, 4, {0x81, 126, 255, 255}},
               {65536, 10, {0x81, 127, 0, 0, 0, 0, 0, 1, 0, 0}}};

static void test_should_stream_extended_lengths(void) {
    uint8_t wire[65549] = {0};

    for (size_t i = 0; i < 4; i++) {
        size_t width = lengths[i].width;
        size_t size = lengths[i].size;
        size_t end = width + size;
        memcpy(wire, lengths[i].header, width);
        memset(wire + width, 0x61, size);
        const uint8_t next[] = {0x81, 0x01, 0x62};
        memcpy(wire + end, next, sizeof next);

        for (size_t cut = 0; cut <= width; cut++)
            run_vector(&(struct socket_vector){
                wire,
                end + 3,
                {{SOCKET_DATA, end, size, 0, NULL}, {SOCKET_DATA, end + 3, 1, 0, NULL}},
                2,
                cut,
                false});
    }
}

static void test_should_stream_beyond_one_record(void) {
    uint8_t wire[65547] = {0x81, 127, 0, 0, 0, 0, 0, 1, 0, 1};
    memset(wire + 10, 0x61, 65535);
    memset(wire + 65545, 0x1e, 2);

    for (size_t cut = 0; cut <= 10; cut++)
        run_vector(&(struct socket_vector){
            wire, sizeof wire, {{SOCKET_DATA, 65547, 65537, 0, NULL}}, 1, cut, false});
}

static void test_should_keep_large_length(void) {
    const uint8_t wire[] = {0x81, 127, 127, 255, 255, 255, 255, 255, 255, 255, 0x61, 0x62};

    every_cut((struct socket_vector){wire, 12, {{SOCKET_DATA, 12, 2, 0, NULL}}, 1, 0, false});
}

static void test_should_reject_nonminimal_lengths(void) {
    broken((uint8_t[]){0x81, 126, 0, 125}, 4, 4, 1002, "nonminimal frame length");
    broken((uint8_t[]){0x81, 127, 0, 0, 0, 0, 0, 0, 255, 255}, 10, 10, 1002,
           "nonminimal frame length");
}
static void test_should_reject_high_length_bit(void) {
    broken((uint8_t[10]){0x81, 127, 128}, 10, 10, 1002, "frame length high bit set");
}
static void test_should_reject_masked_server_messages(void) {
    broken((uint8_t[]){0x81, 0x81, 0, 0, 0, 0, 0x61}, 7, 2, 1002, "masked server frame");
}
static void test_should_reject_reserved_bits(void) {
    for (unsigned bit = 16; bit <= 64; bit *= 2)
        broken((uint8_t[]){(uint8_t)(0x81U | bit), 0}, 2, 2, 1002, "reserved frame bits");
}
static void test_should_reject_unsupported_opcodes(void) {
    for (uint8_t op = 0x83; op <= 0x8f; op++)
        if (op < 0x88 || op > 0x8a)
            broken((uint8_t[]){op, 0}, 2, 2, 1002, "reserved opcode");
}
static void test_should_reject_binary_messages(void) {
    broken((uint8_t[]){0x82, 0}, 2, 2, 1003, "binary message");
}
static void test_should_reject_broken_fragment_order(void) {
    broken((uint8_t[]){128, 0}, 2, 2, 1002, "unexpected continuation");
    broken((uint8_t[]){1, 0, 129, 0}, 4, 4, 1002, "text during fragmentation");
    broken((uint8_t[]){1, 0, 128, 0, 128, 0}, 6, 6, 1002, "unexpected continuation");
}
static void test_should_reject_fragmented_controls(void) {
    for (uint8_t op = 8; op <= 10; op++)
        broken((uint8_t[]){op, 0}, 2, 2, 1002, "fragmented control frame");
}
static void test_should_reject_long_controls(void) {
    for (uint8_t op = 0x88; op <= 0x8a; op++)
        for (uint8_t n = 126; n <= 127; n++)
            broken((uint8_t[]){op, n}, 2, 2, 1002, "oversized control frame");
}
static void test_should_return_ping_between_fragments(void) {
    const uint8_t wire[] = {1, 1,   0xf0, 137, 3,   97,  98, 99,  0,
                            1, 144, 138,  1,   255, 128, 2,  128, 128};

    every_cut((struct socket_vector){wire,
                                     18,
                                     {{SOCKET_DATA, 3, 1, 0, NULL},
                                      {SOCKET_PING, 8, 3, 0, NULL},
                                      {SOCKET_DATA, 11, 1, 0, NULL},
                                      {SOCKET_DATA, 18, 2, 0, NULL}},
                                     4,
                                     0,
                                     false});
}
static void test_should_keep_binary_ping_bytes(void) {
    uint8_t wire[129] = {137, 0, 137, 125};
    memset(wire + 4, 255, 125);

    every_cut((struct socket_vector){
        wire, 129, {{SOCKET_PING, 2, 0, 0, NULL}, {SOCKET_PING, 129, 125, 0, NULL}}, 2, 0, false});
}
static void test_should_skip_empty_messages(void) {
    const uint8_t wire[] = {129, 0, 1, 0, 128, 0, 138, 0, 129, 1, 65};

    every_cut((struct socket_vector){wire, 11, {{SOCKET_DATA, 11, 1, 0, NULL}}, 1, 0, false});
}
static void test_should_accept_utf8_boundaries(void) {
    const uint8_t wire[] = {129, 22,  127, 0xc2, 128, 0xe0, 160, 128,  0xed, 159,  191, 0xf0,
                            144, 128, 128, 0xf4, 143, 191,  191, 0xdf, 191,  0xef, 191, 191};

    every_cut((struct socket_vector){wire, 24, {{SOCKET_DATA, 24, 22, 0, NULL}}, 1, 0, false});
}
static void test_should_reject_invalid_text(void) {
    const uint8_t cases[][6] = {{129, 1, 128},
                                {129, 2, 192, 128},
                                {129, 2, 193, 191},
                                {129, 2, 194, 65},
                                {129, 2, 194, 192},
                                {129, 3, 224, 159, 191},
                                {129, 3, 237, 160, 128},
                                {129, 4, 240, 143, 191, 191},
                                {129, 4, 244, 144, 128, 128},
                                {129, 4, 245, 128, 128, 128},
                                {129, 1, 255}};

    for (size_t i = 0; i < sizeof cases / sizeof cases[0]; i++) {
        size_t n = 2U + cases[i][1];

        broken(cases[i], n, n, 1007, "invalid text UTF-8");
    }
}
static void test_should_reject_incomplete_characters(void) {
    const uint8_t cases[][5] = {{129, 2, 226, 130}, {1, 1, 226, 128, 0}};

    for (size_t n = 4; n <= 5; n++)
        run_vector(&(struct socket_vector){
            cases[n - 4],
            n,
            {{SOCKET_DATA, 3, 1, 0, NULL}, {SOCKET_BROKEN, n, 0, 1007, "invalid text UTF-8"}},
            2,
            3,
            false});
}
static void test_should_preserve_utf8_bounds_across_ping(void) {
    const uint8_t wire[] = {1, 1, 240, 137, 0, 128, 3, 143, 128, 128};

    run_vector(&(struct socket_vector){wire,
                                       10,
                                       {{SOCKET_DATA, 3, 1, 0, NULL},
                                        {SOCKET_PING, 5, 0, 0, NULL},
                                        {SOCKET_BROKEN, 10, 0, 1007, "invalid text UTF-8"}},
                                       3,
                                       0,
                                       false});
}
static void test_should_return_close_code_for_peer_close(void) {
    every_cut((struct socket_vector){
        (uint8_t[]){136, 0}, 2, {{SOCKET_CLOSE, 2, 0, 1000, NULL}}, 1, 0, false});

    const uint16_t codes[] = {1000, 1001, 1002, 1003, 1007, 1008, 1009,
                              1010, 1011, 1012, 1013, 1014, 3000, 4999};

    for (size_t i = 0; i < 14; i++) {
        uint16_t code = codes[i];
        const uint8_t wire[] = {136, 2, (uint8_t)(code >> 8U), (uint8_t)code};

        every_cut((struct socket_vector){wire, 4, {{SOCKET_CLOSE, 4, 0, code, NULL}}, 1, 0, false});
    }
}
static void test_should_end_during_fragmented_text(void) {
    const uint8_t wire[] = {1, 1, 226, 136, 5, 3, 243, 226, 130, 172, 137, 0};

    every_cut((struct socket_vector){
        wire, 12, {{SOCKET_DATA, 3, 1, 0, NULL}, {SOCKET_CLOSE, 10, 0, 1011, NULL}}, 2, 0, false});
}
static void test_should_reject_short_close(void) {
    broken((uint8_t[]){136, 1, 0}, 3, 2, 1002, "one-byte close body");
}
static void test_should_reject_reserved_status(void) {
    const uint16_t codes[] = {0, 999, 1004, 1005, 1006, 1015, 1016, 2999, 5000, 65535};

    for (size_t i = 0; i < 10; i++)
        broken((uint8_t[]){136, 2, (uint8_t)(codes[i] >> 8U), (uint8_t)codes[i]}, 4, 4, 1002,
               "invalid close code");
}
static void test_should_reject_invalid_reason(void) {
    broken((uint8_t[]){136, 3, 3, 232, 255}, 5, 5, 1002, "invalid close reason");
    broken((uint8_t[]){136, 3, 3, 232, 194}, 5, 5, 1002, "invalid close reason");
}

static const uint8_t key[] = {1, 2, 3, 4};
static const enum socket_kind kinds[] = {SOCKET_KIND_TEXT, SOCKET_KIND_PING, SOCKET_KIND_PONG,
                                         SOCKET_KIND_CLOSE};
static const uint8_t first[] = {0x81, 0x89, 0x8a, 0x88};

static void expect_frame(enum socket_kind kind, const uint8_t *body, size_t length,
                         const uint8_t *want, size_t size, const uint8_t mask[4]) {
    uint8_t output[65550] = {0};

    size_t written = socket_write(output, size, kind, body, length, mask);

    EXPECT(written == size);
    EXPECT(!memcmp(output, want, size));
}
static void expect_failure(enum socket_kind kind, const uint8_t *body, size_t length,
                           size_t capacity) {
    uint8_t output[65550] = {0};
    memset(output, 0xaa, sizeof output);

    size_t written = socket_write(output, capacity, kind, body, length, key);

    EXPECT(!written);
    for (size_t i = 0; i < sizeof output; i++)
        EXPECT(output[i] == 0xaa);
}
static void test_should_mask_each_kind(void) {
    for (size_t i = 0; i < 3; i++) {
        const uint8_t want[] = {first[i], 131, 1, 2, 3, 4, 96, 96, 96};

        expect_frame(kinds[i], (uint8_t[]){97, 98, 99}, 3, want, 9, key);
    }

    const uint8_t statuses[][2] = {{232, 234}, {234, 232}, {239, 237}};

    for (size_t i = 0; i < 3; i++) {
        const uint8_t want[] = {136, 130, 1, 2, 3, 4, 2, statuses[i][1]};

        expect_frame(SOCKET_KIND_CLOSE, (uint8_t[]){3, statuses[i][0]}, 2, want, 8, key);
    }
}
static void test_should_use_supplied_key(void) {
    const uint8_t body[] = {97, 97, 97, 97, 97};
    const uint8_t frames[][11] = {{129, 133, 0, 0, 0, 0, 97, 97, 97, 97, 97},
                                  {129, 133, 255, 255, 255, 255, 158, 158, 158, 158, 158}};

    for (size_t i = 0; i < 2; i++)
        expect_frame(SOCKET_KIND_TEXT, body, 5, frames[i], 11, frames[i] + 2);
}
static void test_should_mask_empty_frames(void) {
    for (size_t i = 0; i < 4; i++)
        expect_frame(kinds[i], NULL, 0, (uint8_t[]){first[i], 128, 1, 2, 3, 4}, 6, key);
}
static void test_should_write_shortest_length(void) {
    const uint8_t body[65536] = {0};
    uint8_t want[65550] = {0};
    const uint8_t markers[] = {253, 254, 254, 255};

    for (size_t i = 0; i < 4; i++) {
        size_t width = lengths[i].width;
        size_t size = width + 4 + lengths[i].size;
        memcpy(want, lengths[i].header, width);
        want[1] = markers[i];
        for (size_t j = width; j < size; j++)
            want[j] = key[(j - width) % 4];

        expect_frame(SOCKET_KIND_TEXT, body, lengths[i].size, want, size, key);
    }
}
static void test_should_reject_short_output_unchanged(void) {
    const uint8_t body[65536] = {0};
    const uint8_t letter[] = {97};
    const size_t capacities[] = {0, 5, 6};

    for (size_t i = 0; i < 3; i++)
        expect_failure(SOCKET_KIND_TEXT, letter, 1, capacities[i]);
    expect_failure(SOCKET_KIND_TEXT, letter, SIZE_MAX, 7);
    expect_failure(SOCKET_KIND_TEXT, body, 126, 133);
    expect_failure(SOCKET_KIND_TEXT, body, 65536, 65549);
}
static void test_should_limit_outgoing_controls(void) {
    uint8_t body[126] = {0};
    memset(body, 255, sizeof body);

    for (size_t i = 1; i <= 2; i++) {
        uint8_t want[131] = {first[i], 253, 1, 2, 3, 4};
        for (size_t j = 0; j < 125; j++)
            want[j + 6] = (uint8_t[]){254, 253, 252, 251}[j % 4];

        expect_frame(kinds[i], body, 125, want, 131, key);
        expect_failure(kinds[i], body, 126, 134);
    }

    body[0] = 3;
    body[1] = 232;
    memset(body + 2, 97, 124);

    expect_failure(SOCKET_KIND_CLOSE, body, 126, 134);
}
static void test_should_mask_close_reason(void) {
    uint8_t body[125] = {3, 232};
    memset(body + 2, 97, 123);
    uint8_t want[131] = {136, 253, 1, 2, 3, 4, 2, 234};
    for (size_t j = 0; j < 123; j++)
        want[j + 8] = (uint8_t[]){98, 101, 96, 99}[j % 4];

    expect_frame(SOCKET_KIND_CLOSE, body, 125, want, 131, key);
}
static void test_should_reject_invalid_output(void) {
    const unsigned raw = 99;
    enum socket_kind unknown = SOCKET_KIND_TEXT;
    _Static_assert(sizeof raw == sizeof unknown, "kind width");
    memcpy(&unknown, &raw, sizeof unknown);
    const struct {
        enum socket_kind kind;
        uint8_t body[3];
        size_t length;
    } cases[] = {{SOCKET_KIND_TEXT, {255}, 1},
                 {SOCKET_KIND_CLOSE, {0}, 1},
                 {SOCKET_KIND_CLOSE, {3, 237}, 2},
                 {SOCKET_KIND_CLOSE, {3, 232, 255}, 3},
                 {unknown, {97}, 1}};

    for (size_t i = 0; i < 5; i++)
        expect_failure(cases[i].kind, cases[i].body, cases[i].length, 16);
}
int main(void) {
    test_should_resume_partial_headers();
    test_should_stream_extended_lengths();
    test_should_stream_beyond_one_record();
    test_should_keep_large_length();
    test_should_reject_nonminimal_lengths();
    test_should_reject_high_length_bit();
    test_should_reject_masked_server_messages();
    test_should_reject_reserved_bits();
    test_should_reject_unsupported_opcodes();
    test_should_reject_binary_messages();
    test_should_reject_broken_fragment_order();
    test_should_reject_fragmented_controls();
    test_should_reject_long_controls();
    test_should_return_ping_between_fragments();
    test_should_keep_binary_ping_bytes();
    test_should_skip_empty_messages();
    test_should_accept_utf8_boundaries();
    test_should_reject_invalid_text();
    test_should_reject_incomplete_characters();
    test_should_preserve_utf8_bounds_across_ping();
    test_should_return_close_code_for_peer_close();
    test_should_end_during_fragmented_text();
    test_should_reject_short_close();
    test_should_reject_reserved_status();
    test_should_reject_invalid_reason();
    test_should_mask_each_kind();
    test_should_use_supplied_key();
    test_should_mask_empty_frames();
    test_should_write_shortest_length();
    test_should_reject_short_output_unchanged();
    test_should_limit_outgoing_controls();
    test_should_mask_close_reason();
    test_should_reject_invalid_output();
    return 0;
}
