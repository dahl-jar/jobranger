#ifndef JOBRANGER_JSON_READER_H
#define JOBRANGER_JSON_READER_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

struct text_part {
    const uint8_t *bytes;
    size_t length;
};

void json_space(struct text_part *rest);
bool json_take(struct text_part *rest, uint8_t byte);
bool json_value(struct text_part *rest, size_t depth, struct text_part *value);
bool json_string(struct text_part *rest, struct text_part *text);
bool json_equal(struct text_part text, struct text_part plain);

#endif
