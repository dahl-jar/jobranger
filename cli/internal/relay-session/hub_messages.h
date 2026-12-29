#ifndef JOBRANGER_HUB_MESSAGES_H
#define JOBRANGER_HUB_MESSAGES_H

#include "json_reader.h"
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

enum { HUB_RECORD_LIMIT = 65536, HUB_SEPARATOR = 0x1e, HUB_ID_DIGITS = 20 };
enum hub_kind { HUB_INVOCATION, HUB_COMPLETION, HUB_PING, HUB_CLOSE, HUB_OTHER, HUB_BROKEN };
struct hub_message {
    enum hub_kind kind;
    struct text_part target;
    struct text_part first_argument;
    struct text_part invocation_id;
    struct text_part error;
    bool allow_reconnect;
    const char *fault;
};

struct hub_message hub_message_read(const uint8_t *json, size_t length);
bool hub_handshake_read(const uint8_t *json, size_t length, struct text_part *error,
                        const char **fault);
size_t hub_handshake_write(uint8_t *output, size_t capacity);
size_t hub_ping_write(uint8_t *output, size_t capacity);
size_t hub_id_write(uint8_t output[HUB_ID_DIGITS], uint64_t id);
size_t hub_send_write(uint8_t *output, size_t capacity, uint64_t send_id, const uint8_t *envelope,
                      size_t length);

#endif
