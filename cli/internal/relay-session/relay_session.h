#ifndef JOBRANGER_RELAY_SESSION_H
#define JOBRANGER_RELAY_SESSION_H

#include "json_reader.h"
#include <stddef.h>
#include <stdint.h>

struct relay_session;
enum relay_end_reason {
    RELAY_END_CLOSED,
    RELAY_END_TOO_LARGE,
    RELAY_END_BROKEN_SOCKET,
    RELAY_END_BROKEN_HUB,
    RELAY_END_HANDSHAKE_REFUSED,
    RELAY_END_SILENCE,
    RELAY_END_CALLER
};
enum relay_event_kind {
    RELAY_EVENT_NONE,
    RELAY_EVENT_READY,
    RELAY_EVENT_RECEIVED,
    RELAY_EVENT_SESSIONS_CLOSED,
    RELAY_EVENT_REPLACED,
    RELAY_EVENT_SEND_DONE,
    RELAY_EVENT_SEND_FAILED,
    RELAY_EVENT_ENDED
};
struct relay_event {
    enum relay_event_kind kind;
    uint64_t send_id;
    struct text_part text;
    enum relay_end_reason reason;
};
enum relay_send_result {
    RELAY_SEND_QUEUED,
    RELAY_SEND_TOO_LARGE,
    RELAY_SEND_BUSY,
    RELAY_SEND_ENDED
};

enum { RELAY_MESSAGE_BYTES = 65536, RELAY_FRAME_BYTES = RELAY_MESSAGE_BYTES + 14 };

struct relay_session *relay_session_new(void);
void relay_session_free(struct relay_session *session);
size_t relay_session_read(struct relay_session *session, const uint8_t *bytes, size_t length,
                          int64_t now);
struct relay_event relay_session_next_event(struct relay_session *session);
enum relay_send_result relay_session_send(struct relay_session *session, const uint8_t *envelope,
                                          size_t length, int64_t now, uint64_t *send_id);
void relay_session_cancel(struct relay_session *session, uint64_t send_id);
size_t relay_session_write(struct relay_session *session, uint8_t *output, size_t capacity,
                           const uint8_t mask_key[4], int64_t now);
void relay_session_check_time(struct relay_session *session, int64_t now);
int64_t relay_session_next_time(const struct relay_session *session);
void relay_session_close(struct relay_session *session);

#endif
