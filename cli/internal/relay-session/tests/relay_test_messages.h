#ifndef JOBRANGER_RELAY_TEST_MESSAGES_H
#define JOBRANGER_RELAY_TEST_MESSAGES_H

#define RECORD_END "\x1e"
#define HANDSHAKE "{\"protocol\":\"json\",\"version\":1}" RECORD_END
#define ANSWER "\x81\x03{}" RECORD_END
#define HUB_PING_TEXT "{\"type\":6}" RECORD_END
#define PEER_PING                                                                                  \
    "\x89\x03"                                                                                     \
    "abc"
#define PEER_CLOSE "\x88\x02\x03\xe8"
#define MASKED_SERVER "\x81\x80\0\0\0\0"
#define INVOKE(name, value)                                                                        \
    "{\"type\":1,\"target\":\"" name "\",\"arguments\":[" value "]}" RECORD_END
#define RECEIVE(value) INVOKE("Receive", value)
#define SEND_PREFIX(id)                                                                            \
    "{\"type\":1,\"invocationId\":\"" id "\",\"target\":\"Send\",\"arguments\":["
#define SEND_TEXT(id) SEND_PREFIX(id) "{}]}" RECORD_END
#define COMPLETION(id) "{\"type\":3,\"invocationId\":\"" id "\",\"result\":null}" RECORD_END
#define SEND_ERROR "\"HubException: invalid_envelope\""
#define UNKNOWN "{\"type\":99}" RECORD_END
#define NOTICE "{\"sids\":[\"x\"]}"
#define ZERO_MASK "\0\0\0\0"
#define CLIENT_HELLO "\x81\xa0" ZERO_MASK HANDSHAKE
#define CLIENT_PING "\x81\x8b" ZERO_MASK HUB_PING_TEXT
#define CLIENT_PONG "\x8a\x83" ZERO_MASK "abc"
#define CLIENT_CLOSE "\x88\x82" ZERO_MASK "\x03\xe8"
#define CLIENT_SEND(id) "\x81\xbf" ZERO_MASK SEND_TEXT(id)

#include "relay_session.h"
#include "test_failures.h"
#include <stddef.h>
#include <stdint.h>
#include <string.h>
#define BYTES(value) (const uint8_t *)(value), sizeof(value) - 1
#define FRAME(value) frame(s, now, BYTES(value))
#define TEXT(value) text(s, now, BYTES(value))
#define READ(value) read_all(s, now, BYTES(value))
#define EVENT(kind, value) event(s, RELAY_EVENT_##kind, 0, 0, value)

static const uint8_t key[4] = {0};

static inline size_t server_text(uint8_t *output, const uint8_t *payload, size_t length) {
    size_t width = length < 126 ? 0 : length < 65536 ? 2 : 8;
    output[0] = 0x81;
    output[1] = width == 0 ? (uint8_t)length : width == 2 ? 126 : 127;
    for (size_t i = 0; i < width; i++)
        output[2 + i] = (uint8_t)((uint64_t)length >> (8 * (width - i - 1)));
    memcpy(output + 2 + width, payload, length);
    return length + 2 + width;
}
#define event(session, type, number, cause, value)                                                 \
    expect_event(session,                                                                          \
                 (struct relay_event){.kind = (type), .send_id = (number), .reason = (cause)},     \
                 value)
static inline void expect_event(struct relay_session *s, struct relay_event expected,
                                const char *value) {
    struct relay_event e = relay_session_next_event(s);
    EXPECT(e.kind == expected.kind);
    EXPECT(e.reason == expected.reason);
    EXPECT(e.send_id == expected.send_id);
    EXPECT(e.text.length == strlen(value));
    if (e.text.length)
        EXPECT(memcmp(e.text.bytes, value, e.text.length) == 0);
    else
        EXPECT(!e.text.bytes);
}
static inline void frame(struct relay_session *s, int64_t now, const uint8_t *bytes,
                         size_t length) {
    uint8_t output[RELAY_FRAME_BYTES];
    EXPECT(relay_session_write(s, output, sizeof output, key, now) == length);
    EXPECT(memcmp(output, bytes, length) == 0);
}
static inline void idle(struct relay_session *s, int64_t now) {
    frame(s, now, BYTES(""));
    event(s, RELAY_EVENT_NONE, 0, 0, "");
}
static inline void finish(struct relay_session *s, int64_t now) {
    idle(s, now);
    relay_session_free(s);
}
static inline void end(int64_t now, struct relay_session *s, enum relay_end_reason reason,
                       const char *fault, uint16_t code) {
    event(s, RELAY_EVENT_ENDED, 0, reason, fault);
    if (code) {
        uint8_t reply[] = {0x88, 0x82, 0, 0, 0, 0, (uint8_t)((unsigned)code >> 8U), (uint8_t)code};
        frame(s, now, reply, sizeof reply);
    }
    finish(s, now);
}

#endif
