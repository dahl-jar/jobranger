#include "relay_session.h"
#include "relay_test_messages.h"
#include "test_failures.h"
#include <stddef.h>
#include <stdint.h>
#include <string.h>

static size_t split;
static struct relay_session *fresh(void) {
    struct relay_session *s = relay_session_new();
    EXPECT(s);
    EXPECT(relay_session_next_time(s) == INT64_MAX);
    return s;
}
static struct relay_session *waiting(void) {
    struct relay_session *s = fresh();
    frame(s, 0, BYTES(CLIENT_HELLO));
    return s;
}
static size_t read_to_event(struct relay_session *s, int64_t now, const uint8_t *bytes,
                            size_t length, size_t limit) {
    EXPECT(limit <= length);
    size_t pos = 0;
    while (pos < limit) {
        size_t stop = split == SIZE_MAX ? pos + 1 : pos < split && split < length ? split : length;
        size_t n = relay_session_read(s, bytes + pos, stop - pos, now);
        EXPECT(n && n <= stop - pos);
        pos += n;
    }
    EXPECT(pos == limit);
    return pos;
}
static void read_all(struct relay_session *s, int64_t now, const uint8_t *bytes, size_t length) {
    read_to_event(s, now, bytes, length, length);
}
static void text(struct relay_session *s, int64_t now, const uint8_t *payload, size_t length) {
    uint8_t input[512];
    EXPECT(length <= sizeof input - 10);
    read_all(s, now, input, server_text(input, payload, length));
}
static struct relay_session *ready_session(void) {
    struct relay_session *s = waiting();
    read_all(s, 0, BYTES(ANSWER));
    EVENT(READY, "");
    frame(s, 0, BYTES(CLIENT_PING));
    return s;
}
static void send_request(struct relay_session *s, int64_t now, enum relay_send_result result,
                         uint64_t expected) {
    uint64_t id = 9;
    EXPECT(relay_session_send(s, BYTES("{}"), now, &id) == result);
    EXPECT(id == expected && (result != RELAY_SEND_QUEUED || id != 9));
}
static void test_should_send_handshake_first(void) {
    struct relay_session *s = fresh();
    uint8_t output[38];

    EXPECT(!relay_session_write(s, output, 37, key, 0));

    EXPECT(relay_session_write(s, output, 38, key, 0) == 38);

    EXPECT(!memcmp(output, CLIENT_HELLO, 38));
    finish(s, 0);
}
static struct relay_session *answer_with_suffix(const uint8_t *payload, size_t length) {
    struct relay_session *s = waiting();
    uint8_t input[128];
    size_t count = server_text(input, payload, length);
    read_to_event(s, 0, input, count, 5);
    EXPECT(!relay_session_read(s, input + 5, count - 5, 0));
    EVENT(READY, "");
    frame(s, 0, BYTES(CLIENT_PING));
    read_all(s, 0, input + 5, count - 5);
    return s;
}
static void test_should_keep_first_message_after_handshake(void) {
    struct relay_session *s = answer_with_suffix(BYTES("{}" RECORD_END RECEIVE("{\"x\": 1}")));

    EVENT(RECEIVED, "{\"x\": 1}");
    finish(s, 0);
}
static void test_should_reject_early_record(void) {
    struct relay_session *s = fresh();

    read_all(s, 0, BYTES(ANSWER));

    end(0, s, RELAY_END_BROKEN_HUB, "hub message before handshake", 1002);
}
static void test_should_report_handshake_refusal(void) {
    struct relay_session *s = waiting();

    text(s, 0, BYTES("{\"error\":\"x\"}" RECORD_END));

    end(0, s, RELAY_END_HANDSHAKE_REFUSED, "", 1000);
}
static void test_should_name_malformed_handshake(void) {
    struct relay_session *s = waiting();

    text(s, 0, BYTES(HUB_PING_TEXT));

    end(0, s, RELAY_END_BROKEN_HUB, "message type in handshake", 1002);
}
static void test_should_ping_before_first_send(void) {
    struct relay_session *s = waiting();
    int64_t now = 0;

    READ(ANSWER);
    EVENT(READY, "");

    send_request(s, 0, RELAY_SEND_QUEUED, 1);

    FRAME(CLIENT_PING);
    FRAME(CLIENT_SEND("1"));
    EXPECT(relay_session_next_time(s) == 15000);
    finish(s, 0);
}
static void extended(struct relay_session *s) {
    idle(s, 1);
    relay_session_check_time(s, 30000);
    EVENT(NONE, "");
    relay_session_check_time(s, 30001);
    end(30001, s, RELAY_END_SILENCE, "", 1000);
}
static void test_should_keep_ping_after_handshake(void) {
    struct relay_session *s = answer_with_suffix(BYTES("{}" RECORD_END "{\"ty"));

    text(s, 1, BYTES("pe\":6}" RECORD_END));

    extended(s);
}
static void test_should_keep_split_messages(void) {
    struct relay_session *s = ready_session();
    uint8_t input[128];
    size_t n = server_text(input, BYTES("{\"type\":"));
    n += server_text(input + n, BYTES("6}" RECORD_END RECEIVE("{}")));

    read_all(s, 0, input, n);

    EVENT(RECEIVED, "{}");
    finish(s, 0);
}
static void test_should_answer_ping_between_fragments(void) {
    struct relay_session *s = ready_session();
    uint8_t input[] = "\x01\x01{" PEER_PING "\x80" RECEIVE("{}");
    input[9] = sizeof(RECEIVE("{}")) - 2;

    read_all(s, 0, input, sizeof input - 1);

    EVENT(RECEIVED, "{}");

    uint8_t output[9];
    const uint8_t mask[] = {1, 2, 3, 4};

    EXPECT(relay_session_write(s, output, sizeof output, mask, 0) == 9);

    EXPECT(!memcmp(output, "\x8a\x83\x01\x02\x03\x04\x60\x60\x60", 9));
    finish(s, 0);
}
static void test_should_skip_unknown_messages(void) {
    struct relay_session *s = ready_session();

    text(s, 0, BYTES(UNKNOWN INVOKE("Presence", "{}") INVOKE("X", "{}") RECEIVE("1")));

    EVENT(RECEIVED, "1");
    finish(s, 0);
}
static void test_should_preserve_session_notice(void) {
    struct relay_session *s = ready_session();

    text(s, 0, BYTES(INVOKE("SessionsCl\\u006fsed", NOTICE)));

    EVENT(SESSIONS_CLOSED, NOTICE);
    finish(s, 0);
}
static void test_should_report_replacement_before_end(void) {
    struct relay_session *s = ready_session();
    uint8_t input[128];
    size_t n =
        server_text(input, BYTES(RECEIVE("1") INVOKE("Replaced", "") "{\"type\":7}" RECORD_END));

    size_t pos = read_to_event(s, 0, input, n, 2 + sizeof(RECEIVE("1")) - 1);
    EVENT(RECEIVED, "1");

    pos += read_to_event(s, 0, input + pos, n - pos, sizeof(INVOKE("Replaced", "")) - 1);
    EVENT(REPLACED, "");

    read_all(s, 0, input + pos, n - pos);
    end(0, s, RELAY_END_CLOSED, "", 1000);
}
static void test_should_accept_full_records(void) {
    struct relay_session *s = ready_session();
    uint8_t payload[131072];
    memset(payload, ' ', sizeof payload);
    for (size_t i = 0; i < sizeof payload; i += 65536) {
        memcpy(payload + i, BYTES(RECEIVE("{}")) - 1);
        payload[i + 65535] = 0x1e;
    }
    uint8_t input[131082];
    size_t n = server_text(input, payload, sizeof payload);

    size_t pos = read_to_event(s, 0, input, n, 65546);
    EVENT(RECEIVED, "{}");

    read_all(s, 0, input + pos, n - pos);
    EVENT(RECEIVED, "{}");
    finish(s, 0);
}
static void test_should_close_on_extra_byte(void) {
    struct relay_session *s = ready_session();
    uint8_t input[65543];
    memset(input, ' ', sizeof input);
    memcpy(input, BYTES("\x01\x7e\xff\xff" RECEIVE("{}")) - 1);
    memcpy(input + 65539, BYTES("\x80\x02 \x1e"));

    read_to_event(s, 0, input, sizeof input, 65542);

    end(0, s, RELAY_END_TOO_LARGE, "", 1009);
}
#define BROKEN(payload, fault) broken(payload, sizeof(payload) - 1, fault)
static void broken(const char *payload, size_t length, const char *fault) {
    struct relay_session *s = ready_session();
    text(s, 0, (const uint8_t *)payload, length);
    end(0, s, RELAY_END_BROKEN_HUB, fault, 1002);
}
static void masked(struct relay_session *s) { read_to_event(s, 1, BYTES(MASKED_SERVER), 2); }
static void test_should_name_broken_messages(void) {
    BROKEN("{" RECORD_END, "invalid hub JSON");
    BROKEN("{\"type\":1,\"arguments\":[]}" RECORD_END, "missing target");

    struct relay_session *s = ready_session();

    masked(s);

    end(1, s, RELAY_END_BROKEN_SOCKET, "masked server frame", 1002);
}
static void test_should_name_missing_arguments(void) {
    BROKEN(INVOKE("Receive", ""), "missing Receive argument");
    BROKEN(INVOKE("SessionsClosed", ""), "missing SessionsClosed argument");
}
static void test_should_send_full_record(void) {
    struct relay_session *s = ready_session();
    uint8_t body[65476] = "{}";
    memset(body + 2, ' ', sizeof body - 2);
    uint64_t id = 9;

    EXPECT(relay_session_send(s, body, sizeof body, 0, &id) == RELAY_SEND_TOO_LARGE);
    EXPECT(id == 9);
    idle(s, 0);

    EXPECT(relay_session_send(s, body, sizeof body - 1, 0, &id) == RELAY_SEND_QUEUED);
    EXPECT(id == 1);

    uint8_t output[65550];
    EXPECT(!relay_session_write(s, output, 65549, key, 0));

    EXPECT(relay_session_write(s, output, sizeof output, key, 0) == 65550);

    EXPECT(!memcmp(output, BYTES("\x81\xff\0\0\0\0\0\x01\0\0" ZERO_MASK SEND_PREFIX("1"))));
    EXPECT(!memcmp(output + 72, body, 65475));
    EXPECT(!memcmp(output + 65547, BYTES("]}" RECORD_END)));
    finish(s, 0);
}
static struct relay_session *queued(void) {
    struct relay_session *s = ready_session();
    send_request(s, 0, RELAY_SEND_QUEUED, 1);
    return s;
}
static void test_should_ignore_early_completion(void) {
    struct relay_session *s = queued();
    int64_t now = 1;

    TEXT(COMPLETION("1"));
    EVENT(NONE, "");

    FRAME(CLIENT_SEND("1"));
    send_request(s, 1, RELAY_SEND_BUSY, 9);

    now = 30000;
    relay_session_check_time(s, now);
    EVENT(NONE, "");

    TEXT(COMPLETION("1"));
    event(s, RELAY_EVENT_SEND_DONE, 1, 0, "");
    FRAME(CLIENT_PING);
    finish(s, now);
}
#define REPLIES                                                                                    \
    COMPLETION("01") COMPLETION("18446744073709551617") COMPLETION("\\u0031") COMPLETION("1")
static void test_should_complete_tenth_send(void) {
    const char *const replies[] = {
        COMPLETION("1"), COMPLETION("2"), COMPLETION("3"), COMPLETION("4"), COMPLETION("5"),
        COMPLETION("6"), COMPLETION("7"), COMPLETION("8"), COMPLETION("9"), COMPLETION("10")};
    struct relay_session *s = ready_session();
    uint8_t output[128] = {0};

    for (size_t i = 0; i < sizeof replies / sizeof replies[0]; ++i) {
        uint64_t id = 0;

        EXPECT(relay_session_send(s, BYTES("{}"), 0, &id) == RELAY_SEND_QUEUED);
        EXPECT(id == i + 1);
        EXPECT(relay_session_write(s, output, sizeof output, key, 0));

        text(s, 0, (const uint8_t *)replies[i], strlen(replies[i]));

        event(s, RELAY_EVENT_SEND_DONE, i + 1, 0, "");
    }

    finish(s, 0);
}
static void test_should_keep_connection_after_error(void) {
    struct relay_session *s = queued();
    int64_t now = 0;

    FRAME(CLIENT_SEND("1"));

    TEXT("{\"type\":3,\"invocationId\":\"1\",\"error\":" SEND_ERROR "}" RECORD_END);
    event(s, RELAY_EVENT_SEND_FAILED, 1, 0, SEND_ERROR);

    send_request(s, 0, RELAY_SEND_QUEUED, 2);
    relay_session_free(s);
}
static void test_should_discard_unsent_cancelled_message(void) {
    struct relay_session *s = queued();

    relay_session_cancel(s, 1);

    idle(s, 0);

    send_request(s, 0, RELAY_SEND_QUEUED, 2);
    relay_session_free(s);
}
static void test_should_ignore_late_completion(void) {
    struct relay_session *s = queued();
    int64_t now = 0;
    uint8_t first[sizeof(CLIENT_SEND("1")) - 1];

    EXPECT(relay_session_write(s, first, sizeof first, key, 0) == sizeof first);

    relay_session_cancel(s, 1);
    send_request(s, 0, RELAY_SEND_QUEUED, 2);
    EXPECT(!memcmp(first, CLIENT_SEND("1"), sizeof first));

    relay_session_cancel(s, 1);
    FRAME(CLIENT_SEND("2"));

    TEXT(COMPLETION("1"));
    EVENT(NONE, "");

    TEXT(COMPLETION("2"));
    event(s, RELAY_EVENT_SEND_DONE, 2, 0, "");
    finish(s, 0);
}
static void test_should_prefer_pong_then_ping_over_send(void) {
    struct relay_session *s = queued();
    int64_t now = 15000;

    READ(PEER_PING);

    FRAME(CLIENT_PONG);
    FRAME(CLIENT_PING);
    FRAME(CLIENT_SEND("1"));
    finish(s, now);
}
static void test_should_reset_ping_after_send(void) {
    struct relay_session *s = queued();

    frame(s, 1, BYTES(CLIENT_SEND("1")));

    EXPECT(relay_session_next_time(s) == 15001);

    idle(s, 15000);
    frame(s, 15001, BYTES(CLIENT_PING));
    finish(s, 15001);
}
static void test_should_end_after_hub_silence(void) {
    struct relay_session *s = ready_session();

    read_all(s, 29999, BYTES(PEER_PING));
    relay_session_check_time(s, 30000);

    event(s, RELAY_EVENT_ENDED, 0, RELAY_END_SILENCE, "");

    send_request(s, 30000, RELAY_SEND_ENDED, 9);
    relay_session_cancel(s, 1);
    relay_session_close(s);
    EXPECT(relay_session_next_time(s) == INT64_MAX);

    uint8_t output[8];
    EXPECT(!relay_session_write(s, output, 7, key, 30000));

    EXPECT(relay_session_write(s, output, 8, key, 30000) == 8);

    EXPECT(!memcmp(output, CLIENT_CLOSE, 8));
    finish(s, 30000);
}
static void test_should_expire_before_read(void) {
    struct relay_session *s = ready_session();
    uint8_t input[64];
    size_t n = server_text(input, BYTES(RECEIVE("1")));

    EXPECT(!relay_session_read(s, input, n, 30000));

    end(30000, s, RELAY_END_SILENCE, "", 1000);
}
static void test_should_report_silence_without_write(void) {
    struct relay_session *s = queued();

    text(s, 0, BYTES(RECEIVE("1")));
    relay_session_check_time(s, 30000);

    EVENT(RECEIVED, "1");
    event(s, RELAY_EVENT_ENDED, 0, RELAY_END_SILENCE, "");
    EVENT(NONE, "");
    relay_session_free(s);
}
static void test_should_extend_time_for_ignored_record(void) {
    struct relay_session *s = ready_session();

    text(s, 1, BYTES(UNKNOWN));

    extended(s);
}
static void test_should_answer_peer_close_first(void) {
    struct relay_session *s = queued();

    read_all(s, 15000, BYTES(PEER_PING PEER_CLOSE));

    end(15000, s, RELAY_END_CLOSED, "", 1000);
}
static void test_should_echo_peer_status(void) {
    struct relay_session *s = ready_session();

    read_all(s, 0, BYTES("\x88\x02\x03\xe9"));

    end(0, s, RELAY_END_CLOSED, "", 1001);

    s = ready_session();

    read_all(s, 0, BYTES("\x88\0"));

    end(0, s, RELAY_END_CLOSED, "", 1000);
}
static void test_should_ignore_bytes_after_peer_close(void) {
    struct relay_session *s = ready_session();
    uint8_t input[64] = PEER_CLOSE;
    size_t n = server_text(input + 4, BYTES(RECEIVE("1")));

    read_to_event(s, 0, input, n + 4, 4);

    event(s, RELAY_EVENT_ENDED, 0, RELAY_END_CLOSED, "");
    EVENT(NONE, "");

    EXPECT(!relay_session_read(s, input + 4, n, 0));
    EVENT(NONE, "");

    n = server_text(input, BYTES(RECEIVE("2")));
    EXPECT(!relay_session_read(s, input, n, 0));
    EVENT(NONE, "");

    frame(s, 0, BYTES(CLIENT_CLOSE));
    finish(s, 0);
}
static void test_should_bound_caller_close(void) {
    struct relay_session *s = queued();
    int64_t now = 0;

    READ(PEER_PING);
    relay_session_close(s);

    EXPECT(relay_session_next_time(s) == INT64_MAX);
    FRAME(CLIENT_CLOSE);
    FRAME(CLIENT_PONG);
    idle(s, 0);

    relay_session_check_time(s, 999);
    relay_session_close(s);
    EVENT(NONE, "");

    relay_session_check_time(s, 1000);
    end(1000, s, RELAY_END_CALLER, "", 0);
}
static struct relay_session *closing(void) {
    struct relay_session *s = ready_session();
    relay_session_close(s);
    frame(s, 0, BYTES(CLIENT_CLOSE));
    return s;
}
static void test_should_answer_ping_while_waiting(void) {
    struct relay_session *s = closing();

    read_all(s, 999, BYTES(PEER_PING));

    frame(s, 999, BYTES(CLIENT_PONG));
    EXPECT(relay_session_next_time(s) == 1000);
    finish(s, 999);
}
static void test_should_expire_before_close_reply(void) {
    struct relay_session *s = closing();

    EXPECT(!relay_session_read(s, BYTES(PEER_CLOSE), 1000));

    end(1000, s, RELAY_END_CALLER, "", 0);
}
static void test_should_keep_caller_cause(void) {
    struct relay_session *s = ready_session();

    relay_session_close(s);
    masked(s);

    end(1, s, RELAY_END_CALLER, "", 1000);

    s = closing();

    masked(s);

    end(1, s, RELAY_END_CALLER, "", 0);
}
static void test_should_finish_on_close_reply(void) {
    struct relay_session *s = closing();

    read_all(s, 1, BYTES(PEER_CLOSE));

    end(1, s, RELAY_END_CALLER, "", 0);
}
static void test_should_wait_for_matching_reply(const uint8_t *bytes, size_t length) {
    struct relay_session *s = queued();

    send_request(s, 0, RELAY_SEND_BUSY, 9);
    frame(s, 0, BYTES(CLIENT_SEND("1")));
    send_request(s, 0, RELAY_SEND_BUSY, 9);

    size_t pos = read_to_event(s, 0, bytes, length, length - (sizeof(COMPLETION("1")) - 1));

    event(s, RELAY_EVENT_SEND_DONE, 1, 0, "");

    read_all(s, 0, bytes + pos, length - pos);
    finish(s, 0);
}
static void short_inputs(const uint8_t *bytes, size_t length, size_t boundary) {
    EXPECT(boundary == SIZE_MAX || boundary <= length);
    split = boundary;
    test_should_wait_for_matching_reply(bytes, length);
    test_should_keep_first_message_after_handshake();
    test_should_reject_early_record();
    test_should_report_handshake_refusal();
    test_should_name_malformed_handshake();
    test_should_ping_before_first_send();
    test_should_keep_ping_after_handshake();
    test_should_keep_split_messages();
    test_should_answer_ping_between_fragments();
    test_should_skip_unknown_messages();
    test_should_preserve_session_notice();
    test_should_report_replacement_before_end();
    test_should_name_broken_messages();
    test_should_name_missing_arguments();
    test_should_ignore_early_completion();
    test_should_complete_tenth_send();
    test_should_keep_connection_after_error();
    test_should_ignore_late_completion();
    test_should_prefer_pong_then_ping_over_send();
    test_should_end_after_hub_silence();
    test_should_expire_before_read();
    test_should_report_silence_without_write();
    test_should_extend_time_for_ignored_record();
    test_should_answer_peer_close_first();
    test_should_echo_peer_status();
    test_should_ignore_bytes_after_peer_close();
    test_should_bound_caller_close();
    test_should_answer_ping_while_waiting();
    test_should_expire_before_close_reply();
    test_should_keep_caller_cause();
    test_should_finish_on_close_reply();
}
static void run_splits(void) {
    uint8_t input[256];
    size_t n = server_text(input, BYTES(REPLIES));
    for (size_t i = 0; i <= n; i++)
        short_inputs(input, n, i);
    short_inputs(input, n, SIZE_MAX);
}
int main(void) {
    test_should_send_handshake_first();
    test_should_send_full_record();
    test_should_discard_unsent_cancelled_message();
    test_should_reset_ping_after_send();
    run_splits();
    split = 65545;
    test_should_accept_full_records();
    split = 65542;
    test_should_close_on_extra_byte();
    split = SIZE_MAX;
    test_should_accept_full_records();
    test_should_close_on_extra_byte();
    return 0;
}
