FROM golang:1.24-bookworm

RUN apt-get update \
 && apt-get install -y --no-install-recommends clang lld llvm python3 git curl \
 && rm -rf /var/lib/apt/lists/* \
 && llvm_bin=$(ls -d /usr/lib/llvm-*/bin | sort -V | tail -n 1) \
 && for tool in clang++ lld-link llvm-dlltool; do ln -sf "$llvm_bin/$tool" "/usr/local/bin/$tool"; done \
 && clang++ --version && lld-link --version && command -v llvm-dlltool \
 && git config --system safe.directory '*'

ENV GOTOOLCHAIN=local
