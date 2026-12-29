#ifndef JOBRANGER_TEST_FAILURES_H
#define JOBRANGER_TEST_FAILURES_H

#include <stdio.h>
#include <stdlib.h>

#define TEST_STRINGIFY(value) #value
#define TEST_LINE(value) TEST_STRINGIFY(value)
#define EXPECT(condition)                                                                          \
    do {                                                                                           \
        if (!(condition)) {                                                                        \
            (void)fputs(__FILE__ ":" TEST_LINE(__LINE__) ": " #condition "\n", stderr);            \
            exit(EXIT_FAILURE);                                                                    \
        }                                                                                          \
    } while (0)

#endif
