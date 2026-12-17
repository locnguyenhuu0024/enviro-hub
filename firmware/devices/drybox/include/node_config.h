#pragma once

#if __has_include("secrets.h")
#include "secrets.h"
#else
#include "secrets.example.h"
#define ENVIRO_PLACEHOLDER_CONFIG 1
#endif
