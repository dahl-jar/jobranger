#include "relay_session.h"
#include "hub_messages.h"
#include "json_reader.h"
#include "socket_messages.h"
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

enum session_phase { SEND_HANDSHAKE, WAIT_HANDSHAKE, READY, SEND_CALLER_CLOSE, WAIT_CLOSE, ENDED };
enum {
    PING_MS = 15000,
    SILENCE_MS = 30000,
    CLOSE_MS = 1000,
    NORMAL_CLOSE = 1000,
    PROTOCOL_CLOSE = 1002,
    SIZE_CLOSE = 1009,
    CODE_BYTES = 2
};

struct relay_session {
    enum session_phase phase;
    struct socket_reader reader;
    struct relay_event event;
    enum relay_end_reason reason;
    const char *fault;
    bool close_queued;
    bool end_pending;
    bool ping;
    bool pong_pending;
    uint64_t last_id;
    uint64_t open_id;
    int64_t ping_at;
    int64_t silence_at;
    int64_t close_at;
    size_t id_length;
    size_t record_length;
    size_t outgoing_length;
    size_t pong_length;
    uint8_t open_id_text[HUB_ID_DIGITS];
    uint8_t record[RELAY_MESSAGE_BYTES];
    uint8_t outgoing[RELAY_MESSAGE_BYTES];
    uint8_t pong[SOCKET_CONTROL_BYTES];
    uint8_t control[SOCKET_CONTROL_BYTES];
};

struct relay_session *relay_session_new(void) {
    struct relay_session *session = malloc(sizeof *session);
    if (!session)
        return NULL;
    memset(session, 0, sizeof *session);
    session->phase = SEND_HANDSHAKE;
    session->ping_at = INT64_MAX;
    session->silence_at = INT64_MAX;
    session->close_at = INT64_MAX;
    session->outgoing_length = hub_handshake_write(session->outgoing, sizeof session->outgoing);
    return session;
}

void relay_session_free(struct relay_session *session) { free(session); }

static int64_t add_delay(int64_t now, int64_t delay) {
    return now > INT64_MAX - delay ? INT64_MAX : now + delay;
}

static void finish_close(struct relay_session *session) {
    session->phase = ENDED;
    session->end_pending = true;
    session->pong_pending = false;
}

static void start_close(struct relay_session *session, const enum relay_end_reason reason,
                        uint16_t code, const char *fault) {
    session->reason = reason;
    session->fault = fault;
    session->control[0] = (uint8_t)((unsigned)code >> 8U);
    session->control[1] = (uint8_t)code;
    session->close_queued = true;
    session->outgoing_length = 0;
    session->open_id = 0;
    session->ping = false;
    if (reason == RELAY_END_CALLER)
        session->phase = SEND_CALLER_CLOSE;
    else
        finish_close(session);
}

void relay_session_close(struct relay_session *session) {
    if (session->phase < SEND_CALLER_CLOSE)
        start_close(session, RELAY_END_CALLER, NORMAL_CLOSE, NULL);
}

void relay_session_check_time(struct relay_session *session, int64_t now) {
    if (session->phase == WAIT_CLOSE && now >= session->close_at)
        finish_close(session);
    if (session->phase != READY)
        return;
    if (now >= session->silence_at)
        start_close(session, RELAY_END_SILENCE, NORMAL_CLOSE, NULL);
    else if (now >= session->ping_at)
        session->ping = true;
}

int64_t relay_session_next_time(const struct relay_session *session) {
    if (session->phase == WAIT_CLOSE)
        return session->close_at;
    if (session->phase != READY)
        return INT64_MAX;
    if (!session->ping && session->ping_at < session->silence_at)
        return session->ping_at;
    return session->silence_at;
}

struct relay_event relay_session_next_event(struct relay_session *session) {
    struct relay_event event = session->event;
    session->event = (struct relay_event){0};
    if (event.kind == RELAY_EVENT_NONE && session->end_pending) {
        session->end_pending = false;
        event.kind = RELAY_EVENT_ENDED;
        event.reason = session->reason;
        if (session->fault) {
            event.text.bytes = (const uint8_t *)session->fault;
            event.text.length = strlen(session->fault);
        }
    }
    return event;
}

static bool matches(struct text_part target, const char *name) {
    return json_equal(target,
                      (struct text_part){.bytes = (const uint8_t *)name, .length = strlen(name)});
}

static void accept_invocation(struct relay_session *session, struct hub_message message) {
    if (matches(message.target, "Replaced")) {
        session->event.kind = RELAY_EVENT_REPLACED;
        return;
    }
    bool receive = matches(message.target, "Receive");
    if (!receive && !matches(message.target, "SessionsClosed"))
        return;
    if (!message.first_argument.bytes) {
        start_close(session, RELAY_END_BROKEN_HUB, PROTOCOL_CLOSE,
                    receive ? "missing Receive argument" : "missing SessionsClosed argument");
        return;
    }
    session->event.kind = receive ? RELAY_EVENT_RECEIVED : RELAY_EVENT_SESSIONS_CLOSED;
    session->event.text = message.first_argument;
}

static void accept_completion(struct relay_session *session, struct hub_message message) {
    if (!session->open_id || session->outgoing_length)
        return;
    struct text_part id = {.bytes = session->open_id_text, .length = session->id_length};
    if (!json_equal(message.invocation_id, id))
        return;
    session->event.kind = message.error.bytes ? RELAY_EVENT_SEND_FAILED : RELAY_EVENT_SEND_DONE;
    session->event.text = message.error;
    session->event.send_id = session->open_id;
    session->open_id = 0;
}

static void accept_handshake(struct relay_session *session, int64_t now) {
    struct text_part error = {0};
    const char *fault = NULL;
    if (!hub_handshake_read(session->record, session->record_length, &error, &fault)) {
        if (error.bytes)
            start_close(session, RELAY_END_HANDSHAKE_REFUSED, NORMAL_CLOSE, NULL);
        else
            start_close(session, RELAY_END_BROKEN_HUB, PROTOCOL_CLOSE, fault);
        return;
    }
    session->phase = READY;
    session->ping = true;
    session->ping_at = add_delay(now, PING_MS);
    session->silence_at = add_delay(now, SILENCE_MS);
    session->event.kind = RELAY_EVENT_READY;
}

static void accept_record(struct relay_session *session, int64_t now) {
    if (session->phase == SEND_HANDSHAKE) {
        start_close(session, RELAY_END_BROKEN_HUB, PROTOCOL_CLOSE, "hub message before handshake");
        return;
    }
    if (session->phase == WAIT_HANDSHAKE) {
        accept_handshake(session, now);
        return;
    }
    struct hub_message message = hub_message_read(session->record, session->record_length);
    if (message.kind == HUB_BROKEN) {
        start_close(session, RELAY_END_BROKEN_HUB, PROTOCOL_CLOSE, message.fault);
        return;
    }
    session->silence_at = add_delay(now, SILENCE_MS);
    if (message.kind == HUB_INVOCATION)
        accept_invocation(session, message);
    else if (message.kind == HUB_COMPLETION)
        accept_completion(session, message);
    else if (message.kind == HUB_CLOSE)
        start_close(session, RELAY_END_CLOSED, NORMAL_CLOSE, NULL);
}

static void append_record(struct relay_session *session, const uint8_t *bytes, const size_t length,
                          int64_t now) {
    bool complete = bytes[length - 1] == HUB_SEPARATOR;
    size_t count = length - (size_t)complete;
    if (count >= sizeof session->record - session->record_length) {
        start_close(session, RELAY_END_TOO_LARGE, SIZE_CLOSE, NULL);
        return;
    }
    if (count)
        memcpy(session->record + session->record_length, bytes, count);
    session->record_length += count;
    if (complete) {
        accept_record(session, now);
        session->record_length = 0;
    }
}

static void accept_chunk(struct relay_session *session, struct socket_chunk chunk, int64_t now) {
    bool closing = session->phase == SEND_CALLER_CLOSE || session->phase == WAIT_CLOSE;
    if (chunk.result == SOCKET_DATA && !closing)
        append_record(session, chunk.bytes, chunk.length, now);
    else if (chunk.result == SOCKET_PING) {
        if (chunk.length)
            memcpy(session->pong, chunk.bytes, chunk.length);
        session->pong_length = chunk.length;
        session->pong_pending = true;
    } else if (chunk.result == SOCKET_CLOSE || chunk.result == SOCKET_BROKEN) {
        if (closing)
            finish_close(session);
        else
            start_close(session,
                        chunk.result == SOCKET_CLOSE ? RELAY_END_CLOSED : RELAY_END_BROKEN_SOCKET,
                        chunk.close_code, chunk.fault);
    }
}

size_t relay_session_read(struct relay_session *session, const uint8_t *bytes, const size_t length,
                          int64_t now) {
    relay_session_check_time(session, now);
    size_t pos = 0;
    while (pos < length && session->phase != ENDED && session->event.kind == RELAY_EVENT_NONE) {
        const uint8_t *start = bytes + pos;
        const uint8_t *separator = memchr(start, HUB_SEPARATOR, length - pos);
        size_t offered = separator ? (size_t)(separator - start) + 1 : length - pos;
        struct socket_chunk chunk = socket_reader_next(&session->reader, start, offered);
        if (!chunk.consumed)
            break;
        pos += chunk.consumed;
        accept_chunk(session, chunk, now);
    }
    return pos;
}

static void remember_id(struct relay_session *session, uint64_t id) {
    session->last_id = id;
    session->open_id = id;
    session->id_length = hub_id_write(session->open_id_text, id);
}

enum relay_send_result relay_session_send(struct relay_session *session, const uint8_t *envelope,
                                          const size_t length, int64_t now, uint64_t *send_id) {
    relay_session_check_time(session, now);
    if (session->phase != READY)
        return RELAY_SEND_ENDED;
    if (session->open_id)
        return RELAY_SEND_BUSY;
    if (length > RELAY_MESSAGE_BYTES)
        return RELAY_SEND_TOO_LARGE;
    uint64_t id = session->last_id + 1;
    session->outgoing_length =
        hub_send_write(session->outgoing, sizeof session->outgoing, id, envelope, length);
    if (!session->outgoing_length)
        return RELAY_SEND_TOO_LARGE;
    remember_id(session, id);
    *send_id = id;
    return RELAY_SEND_QUEUED;
}

void relay_session_cancel(struct relay_session *session, uint64_t send_id) {
    if (send_id && session->open_id == send_id) {
        session->open_id = 0;
        session->outgoing_length = 0;
    }
}

static size_t write_control(struct relay_session *session, uint8_t *output, size_t capacity,
                            const uint8_t mask_key[4], int64_t now) {
    if (session->close_queued) {
        size_t n = socket_write(output, capacity, SOCKET_KIND_CLOSE, session->control, CODE_BYTES,
                                mask_key);
        if (n) {
            session->close_queued = false;
            if (session->phase == SEND_CALLER_CLOSE) {
                session->phase = WAIT_CLOSE;
                session->close_at = add_delay(now, CLOSE_MS);
            }
        }
        return n;
    }
    if (session->pong_pending) {
        size_t n = socket_write(output, capacity, SOCKET_KIND_PONG, session->pong,
                                session->pong_length, mask_key);
        if (n)
            session->pong_pending = false;
        return n;
    }
    size_t length = hub_ping_write(session->control, sizeof session->control);
    size_t n = socket_write(output, capacity, SOCKET_KIND_TEXT, session->control, length, mask_key);
    if (n) {
        session->ping = false;
        session->ping_at = add_delay(now, PING_MS);
    }
    return n;
}

static size_t write_text(struct relay_session *session, uint8_t *output, size_t capacity,
                         const uint8_t mask_key[4], int64_t now) {
    if (!session->outgoing_length)
        return 0;
    size_t n = socket_write(output, capacity, SOCKET_KIND_TEXT, session->outgoing,
                            session->outgoing_length, mask_key);
    if (n) {
        session->outgoing_length = 0;
        if (session->phase == SEND_HANDSHAKE)
            session->phase = WAIT_HANDSHAKE;
        else
            session->ping_at = add_delay(now, PING_MS);
    }
    return n;
}

size_t relay_session_write(struct relay_session *session, uint8_t *output, size_t capacity,
                           const uint8_t mask_key[4], int64_t now) {
    relay_session_check_time(session, now);
    if (session->close_queued || session->pong_pending || session->ping)
        return write_control(session, output, capacity, mask_key, now);
    return write_text(session, output, capacity, mask_key, now);
}
