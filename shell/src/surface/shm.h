#pragma once

#include <cstddef>

namespace nexiq::surface {
// A renderer may not resize shared memory after the compositor validates it.
bool seal_shared_buffer(int fd);
bool valid_shared_buffer(int fd, size_t bytes);
}  // namespace nexiq::surface
