#pragma once

namespace nexiq {
// Called before decoding content or opening the daemon connection. A configured
// account must exist and be unprivileged; failures stop the child process.
bool adopt_content_identity();
}  // namespace nexiq
