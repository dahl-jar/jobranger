#include "socket_messages.h"
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <string.h>

enum {
    FINAL_BIT = 0x80,
    RESERVED_BITS = 0x70,
    OPCODE_BITS = 0x0f,
    CONTINUATION = 0,
    TEXT = 1,
    BINARY = 2,
    CLOSE = 8,
    PING = 9,
    PONG = 10,
    MASK_BIT = 0x80,
    MASK_BYTES = 4,
    SHORT_HEADER = 2,
    MEDIUM_HEADER = 4,
    MEDIUM_MARK = 126,
    LONG_MARK = 127,
    NORMAL_CLOSE = 1000,
    PROTOCOL_ERROR = 1002,
    UNSUPPORTED_DATA = 1003,
    INVALID_TEXT = 1007,
    OCTET_BITS = 8,
    STATUS_BYTES = 2,
    CONTINUATION_LOW = 0x80,
    CONTINUATION_HIGH = 0xbf
};

static size_t header_size(uint8_t marker) {
    if (marker < MEDIUM_MARK)
        return SHORT_HEADER;
    if (marker == MEDIUM_MARK)
        return MEDIUM_HEADER;
    if (marker == LONG_MARK)
        return SOCKET_HEADER_BYTES;
    return 0;
}

static bool reject(struct socket_chunk *failure, uint16_t code, const char *fault) {
    failure->result = SOCKET_BROKEN;
    failure->close_code = code;
    failure->fault = fault;
    return false;
}

static bool valid_control(const struct socket_reader *reader, struct socket_chunk *failure) {
    unsigned first = reader->header[0];
    unsigned marker = reader->header[1];
    switch (first & (unsigned)OPCODE_BITS) {
    case CLOSE:
    case PING:
    case PONG:
        if (!(first & (unsigned)FINAL_BIT))
            return reject(failure, PROTOCOL_ERROR, "fragmented control frame");
        if (marker > SOCKET_CONTROL_BYTES)
            return reject(failure, PROTOCOL_ERROR, "oversized control frame");
        return true;
    default:
        return reject(failure, PROTOCOL_ERROR, "reserved opcode");
    }
}

static bool is_valid_start(const struct socket_reader *reader, struct socket_chunk *failure) {
    unsigned first = reader->header[0];
    unsigned marker = reader->header[1];
    if (first & (unsigned)RESERVED_BITS)
        return reject(failure, PROTOCOL_ERROR, "reserved frame bits");
    if (marker & (unsigned)MASK_BIT)
        return reject(failure, PROTOCOL_ERROR, "masked server frame");
    if ((first & (unsigned)OPCODE_BITS) >= CLOSE)
        return valid_control(reader, failure);
    switch (first & (unsigned)OPCODE_BITS) {
    case CONTINUATION:
        return reader->fragmented || reject(failure, PROTOCOL_ERROR, "unexpected continuation");
    case TEXT:
        return !reader->fragmented || reject(failure, PROTOCOL_ERROR, "text during fragmentation");
    case BINARY:
        return reject(failure, UNSUPPORTED_DATA, "binary message");
    default:
        return reject(failure, PROTOCOL_ERROR, "reserved opcode");
    }
}

static uint64_t read_number(const uint8_t *bytes, size_t length) {
    uint64_t value = 0;
    for (size_t i = 0; i < length; i++)
        value = (value << (unsigned)OCTET_BITS) | bytes[i];
    return value;
}

static bool start_body(struct socket_reader *reader, struct socket_chunk *failure) {
    uint8_t marker = reader->header[1];
    uint64_t length = marker;
    if (marker >= MEDIUM_MARK)
        length = read_number(reader->header + SHORT_HEADER, reader->header_length - SHORT_HEADER);
    if ((marker == MEDIUM_MARK && length < MEDIUM_MARK) ||
        (marker == LONG_MARK && length <= UINT16_MAX))
        return reject(failure, PROTOCOL_ERROR, "nonminimal frame length");
    if (length > INT64_MAX)
        return reject(failure, PROTOCOL_ERROR, "frame length high bit set");
    unsigned opcode = reader->header[0] & (unsigned)OPCODE_BITS;
    if (opcode == CLOSE && length == 1)
        return reject(failure, PROTOCOL_ERROR, "one-byte close body");
    if (opcode < CLOSE)
        reader->fragmented = !(reader->header[0] & (unsigned)FINAL_BIT);
    reader->remaining = length;
    return true;
}

static bool start_character(struct socket_utf8 *state, uint8_t byte) {
    if (byte < CONTINUATION_LOW)
        return true;
    if (byte < 0xc2 || byte > 0xf4)
        return false;
    state->low = CONTINUATION_LOW;
    state->high = CONTINUATION_HIGH;
    if (byte <= 0xdf)
        state->needed = 1;
    else if (byte <= 0xef) {
        state->needed = 2;
        if (byte == 0xe0)
            state->low = 0xa0;
        if (byte == 0xed)
            state->high = 0x9f;
    } else {
        state->needed = 3;
        if (byte == 0xf0)
            state->low = 0x90;
        if (byte == 0xf4)
            state->high = 0x8f;
    }
    return true;
}

static bool read_text_bytes(struct socket_utf8 *state, const uint8_t *bytes, size_t length,
                            bool final) {
    for (size_t i = 0; i < length; i++) {
        if (!state->needed) {
            if (!start_character(state, bytes[i]))
                return false;
            continue;
        }
        if (bytes[i] < state->low || bytes[i] > state->high)
            return false;
        state->needed--;
        state->low = CONTINUATION_LOW;
        state->high = CONTINUATION_HIGH;
    }
    return !final || !state->needed;
}

static uint16_t close_status(const uint8_t *body, size_t length, const char **fault) {
    if (!length)
        return NORMAL_CLOSE;
    if (length < STATUS_BYTES) {
        *fault = "one-byte close body";
        return 0;
    }
    uint16_t code = (uint16_t)read_number(body, STATUS_BYTES);
    if (!((code >= NORMAL_CLOSE && code <= UNSUPPORTED_DATA) ||
          (code >= INVALID_TEXT && code <= 1014) || (code >= 3000 && code <= 4999))) {
        *fault = "invalid close code";
        return 0;
    }
    struct socket_utf8 reason = {0};
    if (!read_text_bytes(&reason, body + STATUS_BYTES, length - STATUS_BYTES, true)) {
        *fault = "invalid close reason";
        return 0;
    }
    return code;
}

static struct socket_chunk control_result(const struct socket_reader *reader) {
    unsigned opcode = reader->header[0] & (unsigned)OPCODE_BITS;
    if (opcode == PING)
        return (struct socket_chunk){.result = SOCKET_PING,
                                     .bytes = reader->control_length ? reader->control : NULL,
                                     .length = reader->control_length};
    if (opcode == PONG)
        return (struct socket_chunk){0};
    const char *fault = NULL;
    uint16_t status = close_status(reader->control, reader->control_length, &fault);
    if (!status)
        return (struct socket_chunk){
            .result = SOCKET_BROKEN, .close_code = PROTOCOL_ERROR, .fault = fault};
    return (struct socket_chunk){.result = SOCKET_CLOSE, .close_code = status};
}

static struct socket_chunk read_body(struct socket_reader *reader, const uint8_t *bytes,
                                     size_t length) {
    size_t count = reader->remaining < length ? (size_t)reader->remaining : length;
    reader->remaining -= count;
    struct socket_chunk chunk = {0};
    unsigned opcode = reader->header[0] & (unsigned)OPCODE_BITS;
    if (opcode < CLOSE) {
        bool final = !reader->fragmented && !reader->remaining;
        if (!read_text_bytes(&reader->utf8, bytes, count, final))
            reject(&chunk, INVALID_TEXT, "invalid text UTF-8");
        else if (count)
            chunk = (struct socket_chunk){.result = SOCKET_DATA, .bytes = bytes, .length = count};
    } else {
        if (count) {
            memcpy(reader->control + reader->control_length, bytes, count);
            reader->control_length += count;
        }
        if (!reader->remaining)
            chunk = control_result(reader);
    }
    if (!reader->remaining) {
        reader->header_length = 0;
        reader->control_length = 0;
    }
    chunk.consumed = count;
    return chunk;
}

static bool read_header(struct socket_reader *reader, const uint8_t *bytes, size_t length,
                        struct socket_chunk *chunk) {
    while (chunk->consumed < length) {
        reader->header[reader->header_length++] = bytes[chunk->consumed++];
        if (reader->header_length < SHORT_HEADER)
            continue;
        if (reader->header_length == SHORT_HEADER && !is_valid_start(reader, chunk))
            return false;
        if (reader->header_length == header_size(reader->header[1]))
            return start_body(reader, chunk);
    }
    return false;
}

struct socket_chunk socket_reader_next(struct socket_reader *reader, const uint8_t *bytes,
                                       size_t length) {
    struct socket_chunk chunk = {0};
    while (chunk.consumed < length) {
        if (!reader->remaining && !read_header(reader, bytes, length, &chunk))
            break;
        size_t offset = chunk.consumed;
        chunk = read_body(reader, bytes + offset, length - offset);
        chunk.consumed += offset;
        if (chunk.result != SOCKET_NEED_MORE)
            break;
    }
    return chunk;
}

static uint8_t output_opcode(enum socket_kind kind, const uint8_t *payload, size_t length) {
    if (kind != SOCKET_KIND_TEXT && length > SOCKET_CONTROL_BYTES)
        return 0;
    struct socket_utf8 state = {0};
    const char *fault = NULL;
    switch (kind) {
    case SOCKET_KIND_TEXT:
        return read_text_bytes(&state, payload, length, true) ? TEXT : 0;
    case SOCKET_KIND_PING:
        return PING;
    case SOCKET_KIND_PONG:
        return PONG;
    case SOCKET_KIND_CLOSE:
        return close_status(payload, length, &fault) ? CLOSE : 0;
    default:
        return 0;
    }
}

static uint8_t length_marker(size_t length) {
    if (length < MEDIUM_MARK)
        return (uint8_t)length;
    return length <= UINT16_MAX ? MEDIUM_MARK : LONG_MARK;
}

static size_t write_header(uint8_t *output, const uint8_t opcode, size_t length,
                           const uint8_t key[4]) {
    uint8_t marker = length_marker(length);
    size_t width = header_size(marker);
    output[0] = (uint8_t)((unsigned)FINAL_BIT | opcode);
    output[1] = (uint8_t)((unsigned)MASK_BIT | marker);
    for (size_t i = width; i > SHORT_HEADER; i--) {
        output[i - 1] = (uint8_t)length;
        length >>= (unsigned)OCTET_BITS;
    }
    memcpy(output + width, key, MASK_BYTES);
    return width + MASK_BYTES;
}

size_t socket_write(uint8_t *output, const size_t capacity, enum socket_kind kind,
                    const uint8_t *payload, size_t length, const uint8_t mask_key[4]) {
    size_t overhead = header_size(length_marker(length)) + MASK_BYTES;
    if (capacity < overhead || length > capacity - overhead)
        return 0;
    uint8_t opcode = output_opcode(kind, payload, length);
    if (!opcode)
        return 0;
    size_t offset = write_header(output, opcode, length, mask_key);
    for (size_t i = 0; i < length; i++)
        output[offset + i] = payload[i] ^ mask_key[i % MASK_BYTES];
    return offset + length;
}
