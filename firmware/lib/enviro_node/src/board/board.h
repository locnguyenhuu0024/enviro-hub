#pragma once

#include <cstdint>

namespace enviro::board {

void beginWatchdog();
void feedWatchdog();
uint64_t uptimeMillis();
uint32_t random();
uint32_t freeHeap();
void restart();
const char* hardware();

}
