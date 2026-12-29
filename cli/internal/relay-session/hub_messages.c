#include "hub_messages.h"
#include "json_reader.h"
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <string.h>

enum {
    FIELD_TYPE,
    FIELD_ERROR,
    FIELD_TARGET,
    FIELD_ARGUMENTS,
    FIELD_INVOCATION_ID,
    FIELD_RESULT,
    FIELD_ITEM,
    FIELD_STREAM_IDS,
    FIELD_HEADERS,
    FIELD_SEQUENCE_ID,
    FIELD_ALLOW_RECONNECT,
    FIELD_COUNT
};
enum { HANDSHAKE_FIELD_COUNT = FIELD_ERROR + 1 };

static const char *const FIELD_NAMES[FIELD_COUNT] = {
    "type", "error",     "target",  "arguments",  "invocationId",  "result",
    "item", "streamIds", "headers", "sequenceId", "allowReconnect"};
static const char INVALID_JSON[] = "invalid hub JSON";

struct fields {
    struct text_part values[FIELD_COUNT];
};

static const char *read_field(struct text_part *input, size_t known_count, struct fields *fields) {
    struct text_part key = {0};
    struct text_part value = {0};
    json_space(input);
    if (!json_string(input, &key) || !json_take(input, ':') || !json_value(input, 1, &value))
        return INVALID_JSON;
    for (size_t i = 0; i < known_count; ++i) {
        struct text_part name = {.bytes = (const uint8_t *)FIELD_NAMES[i],
                                 .length = strlen(FIELD_NAMES[i])};
        if (!json_equal(key, name))
            continue;
        if (fields->values[i].bytes)
            return "duplicate hub field";
        fields->values[i] = value;
        break;
    }
    return NULL;
}

static const char *read_fields(struct text_part input, size_t known_count, struct fields *fields) {
    *fields = (struct fields){0};
    if (input.length >= HUB_RECORD_LIMIT)
        return "hub record too large";
    if (!json_take(&input, '{'))
        return INVALID_JSON;
    if (!json_take(&input, '}')) {
        do {
            const char *fault = read_field(&input, known_count, fields);
            if (fault)
                return fault;
        } while (json_take(&input, ','));
        if (!json_take(&input, '}'))
            return INVALID_JSON;
    }
    json_space(&input);
    return input.length ? INVALID_JSON : NULL;
}

static uint8_t first(struct text_part token) { return token.length ? token.bytes[0] : 0; }

bool hub_handshake_read(const uint8_t *json, size_t length, struct text_part *error,
                        const char **fault) {
    struct fields fields = {0};
    *error = (struct text_part){0};
    *fault = read_fields((struct text_part){.bytes = json, .length = length}, HANDSHAKE_FIELD_COUNT,
                         &fields);
    if (*fault)
        return false;
    struct text_part refusal = fields.values[FIELD_ERROR];
    if (fields.values[FIELD_TYPE].bytes)
        *fault = "message type in handshake";
    else if (refusal.bytes && first(refusal) != '"')
        *fault = "invalid handshake error";
    else
        *error = refusal;
    return !*fault && !error->bytes;
}

static bool integer(struct text_part token, uint64_t maximum, uint64_t *value) {
    bool negative = first(token) == '-';
    uint64_t limit = negative ? maximum + 1 : maximum;
    uint64_t magnitude = 0;
    if (!token.length)
        return false;
    for (size_t i = (size_t)negative; i < token.length; ++i) {
        uint8_t c = token.bytes[i];
        if (c < '0' || c > '9')
            return false;
        uint64_t digit = (uint64_t)(c - '0');
        if (magnitude > limit / 10 || (magnitude == limit / 10 && digit > limit % 10))
            return false;
        magnitude = magnitude * 10 + digit;
    }
    *value = negative ? 0 : magnitude;
    return true;
}

static bool strings(struct text_part token, bool object) {
    if (!json_take(&token, object ? '{' : '['))
        return false;
    if (json_take(&token, object ? '}' : ']'))
        return true;
    do {
        struct text_part text = {0};
        json_space(&token);
        if (object) {
            if (!json_string(&token, &text) || !json_take(&token, ':'))
                return false;
            json_space(&token);
        }
        if (!json_string(&token, &text))
            return false;
    } while (json_take(&token, ','));
    return true;
}

static const char *valid_extensions(const struct text_part *v) {
    if (v[FIELD_STREAM_IDS].bytes && !strings(v[FIELD_STREAM_IDS], false))
        return "invalid stream ids";
    if (v[FIELD_HEADERS].bytes && !strings(v[FIELD_HEADERS], true))
        return "invalid headers";
    uint64_t sequence = 0;
    if (v[FIELD_SEQUENCE_ID].bytes && !integer(v[FIELD_SEQUENCE_ID], INT64_MAX, &sequence))
        return "invalid sequence id";
    uint8_t flag = first(v[FIELD_ALLOW_RECONNECT]);
    if (flag && flag != 't' && flag != 'f')
        return "invalid reconnect flag";
    return NULL;
}

static const char *valid_fields(const struct fields *fields) {
    const struct text_part *v = fields->values;
    if (v[FIELD_TARGET].bytes && first(v[FIELD_TARGET]) != '"')
        return "invalid target";
    if (v[FIELD_ARGUMENTS].bytes && first(v[FIELD_ARGUMENTS]) != '[')
        return "invalid arguments";
    if (v[FIELD_INVOCATION_ID].bytes && first(v[FIELD_INVOCATION_ID]) != '"')
        return "invalid invocation id";
    if (v[FIELD_ERROR].bytes && first(v[FIELD_ERROR]) != '"')
        return "invalid hub error";
    return valid_extensions(v);
}

enum {
    INVOCATION = 1,
    STREAM_ITEM,
    COMPLETION,
    STREAM_INVOCATION,
    CANCEL,
    PING_TYPE,
    CLOSE,
    ACK,
    SEQUENCE
};

static const char *required_fields(const struct text_part *v, uint64_t number) {
    if (number >= STREAM_ITEM && number <= CANCEL && !v[FIELD_INVOCATION_ID].bytes)
        return "missing invocation id";
    if (number == INVOCATION || number == STREAM_INVOCATION) {
        if (!v[FIELD_TARGET].bytes)
            return "missing target";
        if (!v[FIELD_ARGUMENTS].bytes)
            return "missing arguments";
    }
    if (number == STREAM_ITEM && !v[FIELD_ITEM].bytes)
        return "missing stream item";
    return NULL;
}

static enum hub_kind sequence_kind(const struct text_part *v, const char **fault) {
    if (v[FIELD_SEQUENCE_ID].bytes)
        return HUB_OTHER;
    *fault = "missing sequence id";
    return HUB_BROKEN;
}

static enum hub_kind completion_kind(const struct text_part *v, const char **fault) {
    if (!v[FIELD_RESULT].bytes || !v[FIELD_ERROR].bytes)
        return HUB_COMPLETION;
    *fault = "completion has result and error";
    return HUB_BROKEN;
}

static enum hub_kind classify(const struct fields *fields, uint64_t number, const char **fault) {
    const struct text_part *v = fields->values;
    *fault = required_fields(v, number);
    if (*fault)
        return HUB_BROKEN;
    switch (number) {
    case INVOCATION:
        return HUB_INVOCATION;
    case COMPLETION:
        return completion_kind(v, fault);
    case PING_TYPE:
        if (!v[FIELD_HEADERS].bytes)
            return HUB_PING;
        *fault = "headers on ping";
        break;
    case CLOSE:
        return HUB_CLOSE;
    case ACK:
    case SEQUENCE:
        return sequence_kind(v, fault);
    default:
        return HUB_OTHER;
    }
    return HUB_BROKEN;
}

static struct text_part interior(struct text_part token) {
    struct text_part text = {0};
    if (token.bytes)
        json_string(&token, &text);
    return text;
}

static void payload(struct hub_message *message, const struct text_part *v) {
    if (message->kind == HUB_INVOCATION) {
        message->target = interior(v[FIELD_TARGET]);
        struct text_part args = v[FIELD_ARGUMENTS];
        json_take(&args, '[');
        if (!json_take(&args, ']'))
            json_value(&args, 2, &message->first_argument);
    }
    if (message->kind == HUB_INVOCATION || message->kind == HUB_COMPLETION)
        message->invocation_id = interior(v[FIELD_INVOCATION_ID]);
    if (message->kind == HUB_COMPLETION || message->kind == HUB_CLOSE)
        message->error = v[FIELD_ERROR];
    if (message->kind == HUB_CLOSE)
        message->allow_reconnect = first(v[FIELD_ALLOW_RECONNECT]) == 't';
}

struct hub_message hub_message_read(const uint8_t *json, size_t length) {
    struct fields fields = {0};
    struct hub_message message = {.kind = HUB_BROKEN};
    message.fault =
        read_fields((struct text_part){.bytes = json, .length = length}, FIELD_COUNT, &fields);
    if (message.fault)
        return message;
    uint64_t number = 0;
    if (!integer(fields.values[FIELD_TYPE], INT32_MAX, &number)) {
        message.fault = "invalid hub type";
        return message;
    }
    message.fault = valid_fields(&fields);
    if (message.fault)
        return message;
    message.kind = classify(&fields, number, &message.fault);
    payload(&message, fields.values);
    return message;
}

static const uint8_t HANDSHAKE[] = "{\"protocol\":\"json\",\"version\":1}";
static const uint8_t PING[] = "{\"type\":6}";
static const uint8_t SEND_START[] = "{\"type\":1,\"invocationId\":\"";
static const uint8_t SEND_ARGUMENTS[] = "\",\"target\":\"Send\",\"arguments\":[";
static const uint8_t SEND_END[] = "]}";

static size_t write_record(uint8_t *output, size_t capacity, struct text_part record) {
    size_t room = capacity < HUB_RECORD_LIMIT ? capacity : HUB_RECORD_LIMIT;
    if (!room || record.length > room - 1)
        return 0;
    memcpy(output, record.bytes, record.length);
    output[record.length] = HUB_SEPARATOR;
    return record.length + 1;
}

size_t hub_handshake_write(uint8_t *output, size_t capacity) {
    return write_record(output, capacity,
                        (struct text_part){.bytes = HANDSHAKE, .length = sizeof HANDSHAKE - 1});
}

size_t hub_ping_write(uint8_t *output, size_t capacity) {
    return write_record(output, capacity,
                        (struct text_part){.bytes = PING, .length = sizeof PING - 1});
}

size_t hub_id_write(uint8_t output[HUB_ID_DIGITS], uint64_t id) {
    size_t digits = 1;
    for (uint64_t n = id; n >= 10; n /= 10)
        digits++;
    for (size_t i = digits; i; --i) {
        output[i - 1] = (uint8_t)('0' + id % 10);
        id /= 10;
    }
    return digits;
}

struct send_record {
    size_t room;
    uint64_t id;
};

size_t hub_send_write(uint8_t *output, size_t capacity, uint64_t send_id, const uint8_t *envelope,
                      size_t length) {
    struct send_record record = {.room = capacity < HUB_RECORD_LIMIT ? capacity : HUB_RECORD_LIMIT,
                                 .id = send_id};
    uint8_t digits[HUB_ID_DIGITS] = {0};
    size_t count = hub_id_write(digits, record.id);
    size_t overhead =
        (sizeof SEND_START - 1) + count + (sizeof SEND_ARGUMENTS - 1) + (sizeof SEND_END - 1) + 1;
    if (overhead > record.room || length > record.room - overhead)
        return 0;
    memcpy(output, SEND_START, sizeof SEND_START - 1);
    output += sizeof SEND_START - 1;
    memcpy(output, digits, count);
    output += count;
    memcpy(output, SEND_ARGUMENTS, sizeof SEND_ARGUMENTS - 1);
    output += sizeof SEND_ARGUMENTS - 1;
    if (length)
        memcpy(output, envelope, length);
    output += length;
    memcpy(output, SEND_END, sizeof SEND_END - 1);
    output[sizeof SEND_END - 1] = HUB_SEPARATOR;
    return overhead + length;
}
