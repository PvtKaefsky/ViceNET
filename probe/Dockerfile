FROM golang:1.24-bookworm

RUN apt-get update \
 && apt-get install -y --no-install-recommends clang lld llvm python3 git curl cmake fonts-dejavu-core \
 && rm -rf /var/lib/apt/lists/* \
 && llvm_bin=$(ls -d /usr/lib/llvm-*/bin | sort -V | tail -n 1) \
 && for tool in clang++ lld-link llvm-dlltool; do ln -sf "$llvm_bin/$tool" "/usr/local/bin/$tool"; done \
 && clang++ --version && lld-link --version && command -v llvm-dlltool \
 && git config --system safe.directory '*'

ENV GOTOOLCHAIN=local

RUN LUAU_REV=3d91c9d5c280c95bfc4be63aac46012cf861d394 \
 && curl -fsSL -o /tmp/luau.tar.gz "https://codeload.github.com/luau-lang/luau/tar.gz/$LUAU_REV" \
 && echo "4d88a27f5811761fced8ac81b5191dbeef2803b07127fc866272fb53f1c2ec90  /tmp/luau.tar.gz" | sha256sum -c - \
 && tar xzf /tmp/luau.tar.gz -C /tmp \
 && cmake -S "/tmp/luau-$LUAU_REV" -B /tmp/luau-build -DCMAKE_BUILD_TYPE=Release -DLUAU_BUILD_CLI=OFF -DLUAU_BUILD_TESTS=OFF \
 && cmake --build /tmp/luau-build --target Luau.VM Luau.Compiler Luau.Ast -j "$(nproc)" \
 && mkdir -p /opt/luau/include /opt/luau/lib \
 && for part in VM Compiler Ast Common; do cp -R "/tmp/luau-$LUAU_REV/$part/include/." /opt/luau/include/; done \
 && cp /tmp/luau-build/*.a /opt/luau/lib/ \
 && rm -rf /tmp/luau.tar.gz "/tmp/luau-$LUAU_REV" /tmp/luau-build

ENV LUAU_DIR=/opt/luau
