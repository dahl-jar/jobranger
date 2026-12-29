#ifndef JOBRANGER_SOCKET_MESSAGES_H
#define JOBRANGER_SOCKET_MESSAGES_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

enum socket_kind { SOCKET_KIND_TEXT, SOCKET_KIND_PING, SOCKET_KIND_PONG, SOCKET_KIND_CLOSE };
enum socket_result { SOCKET_NEED_MORE, SOCKET_DATA, SOCKET_PING, SOCKET_CLOSE, SOCKET_BROKEN };
struct socket_chunk {
    enum socket_result result;
    size_t consumed;
    const uint8_t *bytes;
    size_t length;
    uint16_t close_code;
    const char *fault;
};
enum { SOCKET_HEADER_BYTES = 10, SOCKET_CONTROL_BYTES = 125 };
struct socket_utf8 {
    uint8_t needed;
    uint8_t low;
    uint8_t high;
};
struct socket_reader {
    uint8_t header[SOCKET_HEADER_BYTES];
    uint8_t control[SOCKET_CONTROL_BYTES];
    size_t header_length;
    size_t control_length;
    uint64_t remaining;
    bool fragmented;
    struct socket_utf8 utf8;
};

struct socket_chunk socket_reader_next(struct socket_reader *reader, const uint8_t *bytes,
                                       size_t length);
size_t socket_write(uint8_t *output, size_t capacity, enum socket_kind kind, const uint8_t *payload,
                    size_t length, const uint8_t mask_key[4]);

#endif
