load("@emsdk//emscripten_toolchain:wasm_rules.bzl", "wasm_cc_binary")
load("@rules_cc//cc:cc_binary.bzl", "cc_binary")

cc_binary(
    name = "bridge",
    srcs = ["bridge.cc"],
    linkopts = [
        "-g0",
        "--no-entry",
        "-sSTANDALONE_WASM=1",
        "-sALLOW_MEMORY_GROWTH=1",
        "-sINITIAL_MEMORY=67108864",
        "-sMAXIMUM_MEMORY=1073741824",
        "-sEXPORTED_FUNCTIONS=_mecari_alloc,_mecari_free,_mecari_load,_mecari_analyze,_mecari_output_ptr,_mecari_output_len",
    ],
    deps = [
        "//mecari/web_demo:mecari_web_demo_core",
        "//mecari/web_demo:wasm_icu_init",
    ],
)

wasm_cc_binary(name = "mecari", cc_target = ":bridge")
