#include "hub_messages.h"
#include "json_reader.h"
#include "test_failures.h"
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <string.h>

static void text(struct text_part part, const char *expected) {
    if (!expected) {
        EXPECT(!part.bytes);
        EXPECT(!part.length);
        return;
    }
    EXPECT(part.bytes);
    EXPECT(part.length == strlen(expected));
    EXPECT(memcmp(part.bytes, expected, part.length) == 0);
}

struct answer {
    bool ok;
    const char *error;
    const char *fault;
};
static void handshake(const char *input, struct answer expected) {
    struct text_part part = {.bytes = (const uint8_t *)"old", .length = 3};
    const char *reason = "old";

    EXPECT(hub_handshake_read((const uint8_t *)input, strlen(input), &part, &reason) ==
           expected.ok);

    text(part, expected.error);
    if (expected.fault) {
        EXPECT(reason);
        EXPECT(strcmp(reason, expected.fault) == 0);
    } else
        EXPECT(!reason);
}

static struct hub_message read_message(const char *input, enum hub_kind kind) {
    struct hub_message message = hub_message_read((const uint8_t *)input, strlen(input));

    EXPECT(message.kind == kind);
    EXPECT(!message.fault);
    return message;
}

static void broken(struct hub_message message, const char *fault) {
    EXPECT(message.kind == HUB_BROKEN);
    EXPECT(message.fault);
    EXPECT(strcmp(message.fault, fault) == 0);
    text(message.target, NULL);
    text(message.invocation_id, NULL);
    text(message.error, NULL);
    text(message.first_argument, NULL);
    EXPECT(!message.allow_reconnect);
}

static void reject(const char *input, const char *fault) {
    broken(hub_message_read((const uint8_t *)input, strlen(input)), fault);
}

static struct hub_message nested(size_t levels) {
    char input[160] = "{\"type\":10,\"x\":";
    size_t n = strlen(input);
    memset(input + n, '[', levels);
    input[n + levels] = '0';
    memset(input + n + levels + 1, ']', levels);
    input[n + 2 * levels + 1] = '}';
    return hub_message_read((const uint8_t *)input, n + 2 * levels + 2);
}

static void unchanged(const uint8_t *output, size_t size) {
    for (size_t i = 0; i < size; ++i)
        EXPECT(output[i] == 0xa5);
}

static void test_should_accept_handshake(void) {
    handshake("{}", (struct answer){.ok = true, .error = NULL, .fault = NULL});
    handshake("{\"x\":[1]}", (struct answer){.ok = true, .error = NULL, .fault = NULL});
}

static void test_should_skip_repeated_handshake_extensions(void) {
    handshake("{\"target\":1,\"target\":2}",
              (struct answer){.ok = true, .error = NULL, .fault = NULL});
}

static void test_should_distinguish_refused_handshake(void) {
    handshake("{\"err\\u006fr\":\"no\"}",
              (struct answer){.ok = false, .error = "\"no\"", .fault = NULL});
    handshake("{\"error\":\"\"}", (struct answer){.ok = false, .error = "\"\"", .fault = NULL});
}

static void test_should_reject_bad_handshake(void) {
    handshake("{", (struct answer){.ok = false, .error = NULL, .fault = "invalid hub JSON"});
    handshake("{\"type\":6}",
              (struct answer){.ok = false, .error = NULL, .fault = "message type in handshake"});
    handshake("{\"error\":null}",
              (struct answer){.ok = false, .error = NULL, .fault = "invalid handshake error"});
    handshake("{\"error\":\"a\",\"error\":\"b\"}",
              (struct answer){.ok = false, .error = NULL, .fault = "duplicate hub field"});
}

static void test_should_preserve_first_argument(void) {
    struct hub_message m = read_message("{\"arguments\":[ { \"x\":9007199254740993,\"x\":2 } "
                                        ",0],\"target\":\"R\\u0065ceive\",\"t\\u0079pe\":1}",
                                        HUB_INVOCATION);

    text(m.target, "R\\u0065ceive");
    text(m.first_argument, "{ \"x\":9007199254740993,\"x\":2 }");
}

static void test_should_accept_empty_arguments(void) {
    struct hub_message m =
        read_message("{\"type\":1,\"target\":\"Replaced\",\"arguments\":[]}", HUB_INVOCATION);

    text(m.first_argument, NULL);
}

static void test_should_keep_invocation_id(void) {
    struct hub_message m = read_message(
        "{\"type\":1,\"target\":\"X\",\"invocationId\":\"a\",\"arguments\":[0]}", HUB_INVOCATION);

    text(m.target, "X");
    text(m.invocation_id, "a");
    text(m.first_argument, "0");
}

static void test_should_reject_duplicate_known_name(void) {
    reject("{\"type\":6,\"t\\u0079pe\":6}", "duplicate hub field");
}

static void test_should_accept_duplicate_unknown_name(void) {
    (void)read_message("{\"z\":0,\"type\":6,\"z\":[1]}", HUB_PING);
}

static void test_should_reject_bad_records(void) {
    broken(hub_message_read(NULL, 0), "invalid hub JSON");
    broken(hub_message_read((const uint8_t *)"{\"type\":6}", 11), "invalid hub JSON");
    reject("[]", "invalid hub JSON");
    reject("{}{}", "invalid hub JSON");
    reject("{\"type\":6}junk", "invalid hub JSON");
    reject("\v{\"type\":6}", "invalid hub JSON");
    reject("{\"type\":6,}", "invalid hub JSON");
}

static void test_should_reject_bad_types(void) {
    reject("{}", "invalid hub type");
    reject("{\"Type\":6}", "invalid hub type");
    reject("{\"type\":null}", "invalid hub type");
    reject("{\"type\":\"6\"}", "invalid hub type");
    reject("{\"type\":6.0}", "invalid hub type");
    reject("{\"type\":6e0}", "invalid hub type");
    reject("{\"type\":2147483648}", "invalid hub type");
    reject("{\"type\":-2147483649}", "invalid hub type");
}

static void test_should_skip_future_types(void) {
    (void)read_message("{\"type\":10}", HUB_OTHER);
    (void)read_message("{\"type\":0}", HUB_OTHER);
    (void)read_message("{\"type\":2147483647}", HUB_OTHER);
    (void)read_message("{\"type\":-2147483648}", HUB_OTHER);
}

static void test_should_accept_string_collections(void) {
    (void)read_message("{\"type\":10,\"headers\":{\"x\":\"a\"},\"streamIds\":[\"b\"]}", HUB_OTHER);
}

static void test_should_limit_depth(void) {
    struct hub_message m = nested(63);

    EXPECT(m.kind == HUB_OTHER);
    EXPECT(!m.fault);

    broken(nested(64), "invalid hub JSON");
}

static void test_should_reject_broken_extensions(void) {
    reject("{\"type\":10,\"target\":0}", "invalid target");
    reject("{\"type\":10,\"arguments\":{}}", "invalid arguments");
    reject("{\"type\":10,\"headers\":{\"a\":1}}", "invalid headers");
    reject("{\"type\":10,\"streamIds\":[0]}", "invalid stream ids");
    reject("{\"type\":10,\"x\":\"\\uD800\"}", "invalid hub JSON");
    reject("{\"type\":10,\"headers\":[]}", "invalid headers");
    reject("{\"type\":10,\"streamIds\":{}}", "invalid stream ids");
}

static void test_should_require_fields(void) {
    reject("{\"type\":1,\"arguments\":[]}", "missing target");
    reject("{\"type\":1,\"target\":\"X\"}", "missing arguments");
    reject("{\"type\":2,\"invocationId\":\"1\"}", "missing stream item");
    reject("{\"type\":2,\"item\":null}", "missing invocation id");
    reject("{\"type\":3}", "missing invocation id");
    reject("{\"type\":4,\"target\":\"X\",\"arguments\":[]}", "missing invocation id");
    reject("{\"type\":5}", "missing invocation id");
    reject("{\"type\":8}", "missing sequence id");
    reject("{\"type\":9}", "missing sequence id");
    reject("{\"type\":9,\"sequenceId\":9223372036854775808}", "invalid sequence id");
}

static void test_should_limit_sequence_id(void) {
    (void)read_message("{\"type\":8,\"sequenceId\":9223372036854775807}", HUB_OTHER);
    (void)read_message("{\"type\":9,\"sequenceId\":-9223372036854775808}", HUB_OTHER);
    reject("{\"type\":9,\"sequenceId\":-9223372036854775809}", "invalid sequence id");
}

static void test_should_skip_stream_messages(void) {
    (void)read_message("{\"type\":2,\"item\":null,\"invocationId\":\"a\"}", HUB_OTHER);
    (void)read_message("{\"type\":4,\"target\":\"X\",\"arguments\":[],\"invocationId\":\"a\"}",
                       HUB_OTHER);
    (void)read_message("{\"type\":5,\"invocationId\":\"a\"}", HUB_OTHER);
    (void)read_message("{\"type\":8,\"sequenceId\":1}", HUB_OTHER);
    (void)read_message("{\"type\":9,\"sequenceId\":2}", HUB_OTHER);
}

static void test_should_read_completion(void) {
    struct hub_message m =
        read_message("{\"result\":null,\"invocationId\":\"\\u0031\",\"type\":3}", HUB_COMPLETION);

    text(m.invocation_id, "\\u0031");
    text(m.error, NULL);

    m = read_message("{\"type\":3,\"invocationId\":\"a\"}", HUB_COMPLETION);

    text(m.invocation_id, "a");
    text(m.error, NULL);
}

static void test_should_preserve_error(void) {
    struct hub_message m =
        read_message("{\"type\":3,\"invocationId\":\"1\",\"error\":\"HubException\\u003a bad\"}",
                     HUB_COMPLETION);

    text(m.error, "\"HubException\\u003a bad\"");
}

static void test_should_reject_conflicting_result(void) {
    reject("{\"type\":3,\"invocationId\":\"1\",\"result\":null,\"error\":\"\"}",
           "completion has result and error");
}

static void test_should_read_close(void) {
    struct hub_message m =
        read_message("{\"type\":7,\"allowReconnect\":true,\"error\":\"\"}", HUB_CLOSE);

    EXPECT(m.allow_reconnect);
    text(m.error, "\"\"");

    m = read_message("{\"type\":7}", HUB_CLOSE);

    EXPECT(!m.allow_reconnect);
    text(m.error, NULL);
}

static void test_should_reject_wrong_fields(void) {
    reject("{\"type\":7,\"allowReconnect\":1}", "invalid reconnect flag");
    reject("{\"type\":7,\"error\":null}", "invalid hub error");
    reject("{\"type\":3,\"invocationId\":1}", "invalid invocation id");
    reject("{\"type\":6,\"headers\":{}}", "headers on ping");
}

static void test_should_require_complete_ping(void) {
    const char ping[] = "{\"type\":6}";

    for (size_t i = 0; i < sizeof ping - 1; ++i)
        broken(hub_message_read((const uint8_t *)ping, i), "invalid hub JSON");

    (void)read_message(ping, HUB_PING);
}

static void test_should_limit_input(void) {
    uint8_t input[65536] = "{\"type\":6}";
    memset(input + 10, ' ', 65526);

    struct hub_message m = hub_message_read(input, 65535);

    EXPECT(m.kind == HUB_PING);
    EXPECT(!m.fault);

    broken(hub_message_read(input, 65536), "hub record too large");
}

static void test_should_write_handshake(void) {
    uint8_t out[32] = {0};

    EXPECT(hub_handshake_write(out, sizeof out) == 32);

    EXPECT(memcmp(out, "{\"protocol\":\"json\",\"version\":1}\x1e", 32) == 0);
}

static void test_should_write_ping(void) {
    uint8_t out[11] = {0};

    EXPECT(hub_ping_write(out, sizeof out) == 11);

    EXPECT(memcmp(out, "{\"type\":6}\x1e", 11) == 0);
}

static void test_should_preserve_send_bytes(void) {
    uint8_t out[89] = {0};

    EXPECT(hub_send_write(out, sizeof out, UINT64_MAX, (const uint8_t *)"{ \"a\":1 }", 9) == 89);

    EXPECT(memcmp(out,
                  "{\"type\":1,\"invocationId\":\"18446744073709551615\",\"target\":\"Send\","
                  "\"arguments\":[{ \"a\":1 }]}\x1e",
                  89) == 0);
}

static void test_should_limit_send(void) {
    uint8_t out[65537] = {0};
    uint8_t expected[65536] =
        "{\"type\":1,\"invocationId\":\"1\",\"target\":\"Send\",\"arguments\":[\"";
    uint8_t value[65476] = {0};
    memset(expected + 59, 'a', 65473);
    memcpy(expected + 65532, "\"]}\x1e", 4);
    memset(value, 'a', sizeof value);
    value[0] = '"';
    value[65474] = '"';

    EXPECT(hub_send_write(out, sizeof out, 1, value, 65475) == 65536);

    EXPECT(memcmp(out, expected, sizeof expected) == 0);

    memset(out, 0xa5, sizeof out);
    value[65474] = 'a';
    value[65475] = '"';

    EXPECT(!hub_send_write(out, sizeof out, 1, value, sizeof value));

    unchanged(out, sizeof out);
}

static void test_should_preserve_short_buffers(void) {
    uint8_t out[64] = {0};
    memset(out, 0xa5, sizeof out);
    const uint8_t value[] = "{}";

    EXPECT(!hub_handshake_write(out, 31));
    EXPECT(!hub_ping_write(out, 10));
    EXPECT(!hub_send_write(out, 62, 1, value, 2));

    EXPECT(!hub_handshake_write(out, 0));
    EXPECT(!hub_ping_write(out, 0));
    EXPECT(!hub_send_write(out, 0, 1, value, 2));

    unchanged(out, sizeof out);

    EXPECT(!hub_handshake_write(NULL, 0));
    EXPECT(!hub_ping_write(NULL, 0));
    EXPECT(!hub_send_write(NULL, 0, 1, value, 2));
}

int main(void) {
    test_should_accept_handshake();
    test_should_skip_repeated_handshake_extensions();
    test_should_distinguish_refused_handshake();
    test_should_reject_bad_handshake();
    test_should_preserve_first_argument();
    test_should_accept_empty_arguments();
    test_should_keep_invocation_id();
    test_should_reject_duplicate_known_name();
    test_should_accept_duplicate_unknown_name();
    test_should_reject_bad_records();
    test_should_reject_bad_types();
    test_should_skip_future_types();
    test_should_accept_string_collections();
    test_should_limit_depth();
    test_should_reject_broken_extensions();
    test_should_require_fields();
    test_should_limit_sequence_id();
    test_should_skip_stream_messages();
    test_should_read_completion();
    test_should_preserve_error();
    test_should_reject_conflicting_result();
    test_should_read_close();
    test_should_reject_wrong_fields();
    test_should_require_complete_ping();
    test_should_limit_input();
    test_should_write_handshake();
    test_should_write_ping();
    test_should_preserve_send_bytes();
    test_should_limit_send();
    test_should_preserve_short_buffers();
    return 0;
}
