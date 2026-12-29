#include "json_reader.h"
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <string.h>

enum {
    JSON_MAX_DEPTH = 64,
    HIGH_START = 0xd800,
    LOW_START = 0xdc00,
    AFTER_LOW = 0xe000,
    PAIR_START = 0x10000,
    MAX_POINT = 0x10ffff,
    CONTINUATION = 0x80,
    PAYLOAD = 0x3f,
    SHIFT = 6
};

static uint8_t next_byte(struct text_part *rest) {
    uint8_t byte = *rest->bytes;
    ++rest->bytes;
    --rest->length;
    return byte;
}

static bool consume(struct text_part *rest, uint8_t byte) {
    if (!rest->length || *rest->bytes != byte)
        return false;
    next_byte(rest);
    return true;
}

void json_space(struct text_part *rest) {
    while (rest->length) {
        uint8_t c = *rest->bytes;
        if (c != ' ' && c != '\t' && c != '\n' && c != '\r')
            break;
        next_byte(rest);
    }
}

bool json_take(struct text_part *rest, uint8_t byte) {
    json_space(rest);
    return consume(rest, byte);
}

static bool hex_unit(struct text_part *rest, uint32_t *unit) {
    if (rest->length < 4)
        return false;
    *unit = 0;
    for (size_t i = 0; i < 4; ++i) {
        uint8_t c = next_byte(rest);
        *unit <<= 4U;
        if (c >= '0' && c <= '9')
            *unit += c - '0';
        else if (c >= 'a' && c <= 'f')
            *unit += c - 'a' + 10;
        else if (c >= 'A' && c <= 'F')
            *unit += c - 'A' + 10;
        else
            return false;
    }
    return true;
}

static bool unicode_escape(struct text_part *rest, uint32_t *point) {
    if (!hex_unit(rest, point))
        return false;
    if (*point < HIGH_START || *point >= AFTER_LOW)
        return true;
    if (*point >= LOW_START)
        return false;
    if (!consume(rest, '\\') || !consume(rest, 'u'))
        return false;
    uint32_t low = 0;
    if (!hex_unit(rest, &low) || low < LOW_START || low >= AFTER_LOW)
        return false;
    *point = PAIR_START + ((*point - HIGH_START) << 10U) + (low - LOW_START);
    return true;
}

static bool escape(struct text_part *rest, uint32_t *point) {
    static const uint8_t ESCAPES[256] = {['"'] = '"',  ['\\'] = '\\', ['/'] = '/',  ['b'] = '\b',
                                         ['f'] = '\f', ['n'] = '\n',  ['r'] = '\r', ['t'] = '\t'};
    if (!rest->length)
        return false;
    uint8_t code = next_byte(rest);
    if (code == 'u')
        return unicode_escape(rest, point);
    *point = ESCAPES[code];
    return *point != 0;
}

static bool valid_point(uint32_t point, uint32_t minimum) {
    return point >= minimum && point <= MAX_POINT && (point < HIGH_START || point >= AFTER_LOW);
}

static bool multibyte(struct text_part *rest, uint8_t lead, uint32_t *point) {
    if (lead < 0xc2 || lead > 0xf4)
        return false;
    size_t count = lead < 0xe0 ? 1 : lead < 0xf0 ? 2 : 3;
    static const uint32_t MINIMUM[] = {0, 0x80, 0x800, PAIR_START};
    if (rest->length < count)
        return false;
    *point = lead & ((unsigned)PAYLOAD >> count);
    for (size_t i = 0; i < count; ++i) {
        uint8_t c = next_byte(rest);
        if ((c & 0xc0U) != CONTINUATION)
            return false;
        *point = (*point << (unsigned)SHIFT) | (c & (unsigned)PAYLOAD);
    }
    return valid_point(*point, MINIMUM[count]);
}

static bool scalar(struct text_part *rest, uint32_t *point) {
    uint8_t c = next_byte(rest);
    if (c == '\\')
        return escape(rest, point);
    if (c >= CONTINUATION)
        return multibyte(rest, c, point);
    *point = c;
    return c >= 0x20 && c != '"';
}

static size_t utf8(uint32_t point, uint8_t bytes[4]) {
    if (point < CONTINUATION) {
        bytes[0] = (uint8_t)point;
        return 1;
    }
    static const uint8_t LEADS[] = {0, 0, 0xc0, 0xe0, 0xf0};
    size_t width = point < 0x800 ? 2 : point < PAIR_START ? 3 : 4;
    for (size_t i = width - 1; i > 0; --i) {
        bytes[i] = (uint8_t)((unsigned)CONTINUATION | (point & (unsigned)PAYLOAD));
        point >>= (unsigned)SHIFT;
    }
    bytes[0] = (uint8_t)(LEADS[width] | point);
    return width;
}

bool json_equal(struct text_part text, struct text_part plain) {
    if (!text.bytes || !plain.bytes)
        return false;
    while (text.length) {
        uint32_t point = 0;
        if (!scalar(&text, &point))
            return false;
        uint8_t bytes[4] = {0};
        size_t width = utf8(point, bytes);
        if (width > plain.length || memcmp(bytes, plain.bytes, width) != 0)
            return false;
        plain.bytes += width;
        plain.length -= width;
    }
    return !plain.length;
}

static bool interior(struct text_part *rest, struct text_part *text) {
    if (!consume(rest, '"'))
        return false;
    *text = *rest;
    while (rest->length) {
        if (consume(rest, '"')) {
            text->length -= rest->length + 1;
            return true;
        }
        uint32_t point = 0;
        if (!scalar(rest, &point))
            return false;
    }
    return false;
}

bool json_string(struct text_part *rest, struct text_part *text) {
    if (interior(rest, text))
        return true;
    *rest = (struct text_part){0};
    *text = (struct text_part){0};
    return false;
}

static bool digits(struct text_part *rest) {
    size_t start = rest->length;
    while (rest->length && *rest->bytes >= '0' && *rest->bytes <= '9')
        next_byte(rest);
    return start != rest->length;
}

static bool number(struct text_part *rest) {
    consume(rest, '-');
    if (!consume(rest, '0') && !digits(rest))
        return false;
    if (consume(rest, '.') && !digits(rest))
        return false;
    if (!consume(rest, 'e') && !consume(rest, 'E'))
        return true;
    if (!consume(rest, '+'))
        consume(rest, '-');
    return digits(rest);
}

static bool literal(struct text_part *rest, const char *word) {
    size_t n = strlen(word);
    if (rest->length < n || memcmp(rest->bytes, word, n) != 0)
        return false;
    rest->bytes += n;
    rest->length -= n;
    return true;
}

static bool primitive(struct text_part *rest) {
    struct text_part text = {0};
    switch (*rest->bytes) {
    case '"':
        return json_string(rest, &text);
    case 't':
        return literal(rest, "true");
    case 'f':
        return literal(rest, "false");
    case 'n':
        return literal(rest, "null");
    default:
        return number(rest);
    }
}

static bool member(struct text_part *rest, uint64_t objects) {
    if (!(objects & 1U))
        return true;
    struct text_part key = {0};
    json_space(rest);
    return json_string(rest, &key) && json_take(rest, ':');
}

static bool start_value(struct text_part *rest, size_t depth, size_t *open, bool *complete,
                        uint64_t *objects) {
    if (!member(rest, *objects))
        return false;
    json_space(rest);
    if (!rest->length)
        return false;
    uint8_t c = *rest->bytes;
    if (c == '[' || c == '{') {
        if (depth + *open >= JSON_MAX_DEPTH)
            return false;
        next_byte(rest);
        *complete = json_take(rest, c == '{' ? '}' : ']');
        if (!*complete) {
            *objects = (*objects << 1U) | (uint64_t)(c == '{');
            ++(*open);
        }
    } else {
        if (!primitive(rest))
            return false;
        *complete = true;
    }
    return true;
}

static bool token(struct text_part *rest, size_t depth) {
    size_t open = 0;
    uint64_t objects = 0;
    bool complete = false;
    do {
        if (complete) {
            if (json_take(rest, ',')) {
                complete = false;
                continue;
            }
            if (!json_take(rest, (objects & 1U) ? '}' : ']'))
                return false;
            objects >>= 1U;
            --open;
            continue;
        }
        if (!start_value(rest, depth, &open, &complete, &objects))
            return false;
    } while (open);
    return true;
}

bool json_value(struct text_part *rest, size_t depth, struct text_part *value) {
    json_space(rest);
    *value = *rest;
    if (rest->length && token(rest, depth)) {
        value->length -= rest->length;
        return true;
    }
    *rest = (struct text_part){0};
    *value = (struct text_part){0};
    return false;
}
