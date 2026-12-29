#include "relay_session.h"
#include "relay_test_messages.h"
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <stdlib.h>

extern _Noreturn void abort(void);
extern int LLVMFuzzerTestOneInput(const uint8_t *bytes, size_t length);

struct replay {
    struct relay_session *session;
    int64_t now;
    uint64_t id;
    bool has_ended;
    uint8_t output[RELAY_FRAME_BYTES];
};

static void drain_events(struct relay_session *session, bool *has_ended) {
    for (;;) {
        struct relay_event event = relay_session_next_event(session);
        if (event.kind == RELAY_EVENT_NONE)
            return;
        if (*has_ended || event.text.length >= RELAY_MESSAGE_BYTES)
            abort();
        for (size_t i = 0; i < event.text.length; i++) {
            volatile uint8_t byte = event.text.bytes[i];
            (void)byte;
        }
        *has_ended = event.kind == RELAY_EVENT_ENDED;
    }
}
static void read_bytes(struct relay_session *session, const uint8_t *bytes, size_t length,
                       int64_t now, bool *has_ended) {
    do {
        size_t n = relay_session_read(session, bytes, length, now);
        if (n > length)
            abort();
        drain_events(session, has_ended);
        if (!n)
            break;
        length -= n;
        bytes += n;
    } while (length);
}
static size_t write_once(struct replay *run, size_t capacity, const uint8_t *mask) {
    size_t n = relay_session_write(run->session, run->output, capacity, mask, run->now);
    if (n > capacity)
        abort();
    drain_events(run->session, &run->has_ended);
    return n;
}
static uint32_t number(const uint8_t *bytes) {
    uint32_t n = 0;
    for (size_t i = 0; i < 4; i++)
        n = (n << 8U) | (uint32_t)bytes[i];
    return n;
}
static void advance(struct replay *run, uint32_t value) {
    run->now = run->now > INT64_MAX - value ? INT64_MAX : run->now + value;
    relay_session_check_time(run->session, run->now);
    (void)relay_session_next_time(run->session);
}
static size_t operation(struct replay *run, const uint8_t *bytes, size_t length) {
    enum { READ, TIME, SEND, WRITE, CANCEL, CLOSE, COUNT };
    unsigned op = bytes[0] % COUNT;
    if (op == CANCEL) {
        relay_session_cancel(run->session, run->id);
        return 1;
    }
    if (op == CLOSE) {
        relay_session_close(run->session);
        return 1;
    }
    if (length < 5)
        return 0;
    uint32_t value = number(bytes + 1);
    if (op == TIME) {
        advance(run, value);
        return 5;
    }
    if (op == WRITE) {
        if (length < 9)
            return 0;
        write_once(run, value > RELAY_FRAME_BYTES ? RELAY_FRAME_BYTES : value, bytes + 5);
        return 9;
    }
    size_t n = value > length - 5 ? length - 5 : value;
    if (op == READ)
        read_bytes(run->session, bytes + 5, n, run->now, &run->has_ended);
    else
        (void)relay_session_send(run->session, bytes + 5, n, run->now, &run->id);
    return 5 + n;
}
static void replay(const uint8_t *bytes, size_t length, bool ready) {
    struct replay run = {.session = relay_session_new()};
    if (!run.session)
        abort();
    const uint8_t mask[4] = {0};
    if (ready) {
        const uint8_t answer[] = ANSWER;
        if (!write_once(&run, sizeof run.output, mask))
            abort();
        if (relay_session_read(run.session, answer, sizeof answer - 1, 0) != sizeof answer - 1)
            abort();
        if (relay_session_next_event(run.session).kind != RELAY_EVENT_READY)
            abort();
        if (!write_once(&run, sizeof run.output, mask))
            abort();
    }
    while (length) {
        size_t used = operation(&run, bytes, length);
        if (!used)
            break;
        drain_events(run.session, &run.has_ended);
        bytes += used;
        length -= used;
    }
    while (write_once(&run, sizeof run.output, mask)) {
    }
    relay_session_free(run.session);
}
int LLVMFuzzerTestOneInput(const uint8_t *bytes, size_t length) {
    replay(bytes, length, false);
    replay(bytes, length, true);
    return 0;
}
