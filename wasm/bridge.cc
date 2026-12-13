// SPDX-License-Identifier: Apache-2.0
#include <cstdint>
#include <cstdlib>
#include <memory>
#include <string>

#include "mecari/web_demo/mecari_web_demo_core.h"
#include "mecari/web_demo/wasm_icu_init.h"

namespace {
std::unique_ptr<mecari::web_demo::MecariWebDemoEngine> engine;
std::string output;

std::string Quote(const std::string& s) {
  std::string out = "\"";
  constexpr char hex[] = "0123456789abcdef";
  for (unsigned char c : s) {
    if (c == '"' || c == '\\') {
      out += '\\';
      out += c;
    } else if (c < 32) {
      out += "\\u00";
      out += hex[c >> 4];
      out += hex[c & 15];
    } else {
      out += c;
    }
  }
  return out + '"';
}
}  // namespace

// Each WASM instance owns one engine. Calls must be serialized by the host.
extern "C" {
uint32_t mecari_alloc(uint32_t n) {
  return reinterpret_cast<uintptr_t>(std::malloc(n ? n : 1));
}
void mecari_free(uint32_t p) { std::free(reinterpret_cast<void*>(p)); }
uint32_t mecari_output_ptr() {
  return reinterpret_cast<uintptr_t>(output.data());
}
uint32_t mecari_output_len() { return output.size(); }
int mecari_load(uint32_t p, uint32_t n) {
  auto status = mecari::web_demo::EnsureIcuDataInitialized();
  if (!status.ok()) {
    output = std::string(status.message());
    return 1;
  }
  auto candidate = std::make_unique<mecari::web_demo::MecariWebDemoEngine>();
  status = candidate->LoadModelBytes("default",
                                     {reinterpret_cast<const char*>(p), n});
  if (!status.ok()) {
    output = std::string(status.message());
    return 1;
  }
  engine = std::move(candidate);
  output.clear();
  return 0;
}
int mecari_analyze(uint32_t p, uint32_t n) {
  if (!engine) {
    output = "model is not loaded";
    return 1;
  }
  auto result =
      engine->Analyze("default", {reinterpret_cast<const char*>(p), n});
  if (!result.ok()) {
    output = std::string(result.status().message());
    return 1;
  }
  const auto& r = *result;
  output = "{\"normalized_text\":" + Quote(r.normalized_text) +
           ",\"has_pitch_accent\":" + (r.has_pitch_accent ? "true" : "false") +
           ",\"tokens\":[";
  bool first = true;
  for (const auto& t : r.tokens) {
    if (!first) output += ',';
    first = false;
    output += "{\"surface\":" + Quote(t.surface) +
              ",\"normalized_surface\":" + Quote(t.normalized_surface) +
              ",\"leading_whitespace\":" + Quote(t.leading_whitespace) +
              ",\"begin\":" + std::to_string(t.orig_byte_begin) +
              ",\"end\":" + std::to_string(t.orig_byte_end) + ",\"parts\":[";
    bool first_part = true;
    for (const auto& part : t.pron_parts) {
      if (!first_part) output += ',';
      first_part = false;
      output += "{\"pronunciation\":" + Quote(part.pronunciation) +
                ",\"has_accent\":" + (part.has_accent ? "true" : "false") +
                ",\"phrase_start\":" + (part.phrase_start ? "true" : "false") +
                ",\"accent_type\":" + std::to_string(part.accent_type) + '}';
    }
    output += "]}";
  }
  output += "],\"trailing_whitespace\":" + Quote(r.trailing_whitespace) + '}';
  return 0;
}
}
