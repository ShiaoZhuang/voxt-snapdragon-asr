#!/usr/bin/env bash
# Host side only. Supply the two QAIC outputs generated from this revision's htp_iface.idl.
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
: "${VOXT_LLVM_MINGW:?}" "${HEXAGON_SDK_ROOT:?}" "${OPENCL_HEADERS:?}" "${OPENCL_IMPORT:?}" "${PATCHED_LLAMA:?}" "${QAIC_OUTPUT:?}"
export VOXT_LLVM_MINGW
src="$root/.local/product-llama"
build="$root/.local/host-build"
if [[ ! -d "$src" ]]; then
  mkdir -p "$root/.local"
  cp -cR "$PATCHED_LLAMA" "$src"
  python3 - "$src" <<'PY'
from pathlib import Path
import sys
p=Path(sys.argv[1])/'ggml/src/ggml-hexagon/CMakeLists.txt'
s=p.read_text()
old='build_idl(htp/htp_iface.idl htp_iface)'
assert s.count(old)==1
p.write_text(s.replace(old, 'foreach(f IN ITEMS htp_iface_stub.c htp_iface.h)\n    configure_file("${VOXT_QAIC_OUTPUT}/${f}" "${CMAKE_CURRENT_BINARY_DIR}/${f}" COPYONLY)\nendforeach()'))
PY
fi
server="$src/tools/server/CMakeLists.txt"
if ! grep -q VOXT_ENTERPRISE_OFFLINE "$server"; then
  echo 'target_compile_definitions(qwen3_asr_server PRIVATE VOXT_ENTERPRISE_OFFLINE)' >> "$server"
fi
cmake -S "$src" -B "$build" -DCMAKE_BUILD_TYPE=Release -DVOXT_QAIC_OUTPUT="$QAIC_OUTPUT" \
 -DCMAKE_TOOLCHAIN_FILE="$root/scripts/win-arm64/llvm-mingw.cmake" -DGGML_NATIVE=OFF -DGGML_CPU_ARM_ARCH=armv8.2-a+dotprod \
 -DCMAKE_C_FLAGS=-D_WIN32_WINNT=0x0A00 -DCMAKE_CXX_FLAGS=-D_WIN32_WINNT=0x0A00 -DCMAKE_EXE_LINKER_FLAGS=-static \
 -DGGML_OPENMP=OFF -DGGML_OPENCL=ON -DGGML_OPENCL_USE_ADRENO_KERNELS=ON -DOpenCL_INCLUDE_DIR="$OPENCL_HEADERS" -DOpenCL_LIBRARY="$OPENCL_IMPORT" \
 -DGGML_HEXAGON=ON -DPREBUILT_LIB_DIR=windows_aarch64 -DHEXAGON_SDK_ROOT="$HEXAGON_SDK_ROOT" -DHEXAGON_TOOLS_ROOT="$HEXAGON_SDK_ROOT/tools/HEXAGON_Tools/21.0.04" \
 -DBUILD_SHARED_LIBS=OFF -DLLAMA_VOXT_SOURCE="$root/native" -DLLAMA_BUILD_COMMIT=e412c6f468b7b9e0f16f2540244236f8ad68e9ae -DLLAMA_BUILD_NUMBER=0 \
 -DLLAMA_BUILD_TESTS=OFF -DLLAMA_BUILD_EXAMPLES=OFF -DLLAMA_BUILD_TOOLS=ON -DLLAMA_BUILD_SERVER=ON -DLLAMA_BUILD_BORINGSSL=OFF -DLLAMA_OPENSSL=OFF -DLLAMA_BUILD_UI=OFF -DLLAMA_USE_PREBUILT_UI=OFF
cmake --build "$build" --target qwen3_asr_server --parallel 6
