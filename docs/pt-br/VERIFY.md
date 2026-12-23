# Conferir uma versão

<!-- description: Confira os hashes, as assinaturas, a prova de origem e os SBOMs de uma versão do Mitoshi, e compile a mesma versão de novo na sua máquina. -->

Rode estes blocos de Bash em ordem, a partir de um checkout limpo da tag revisada. Use um commit local em que você confia, um GitHub CLI conectado, cosign 3, jq, Docker Buildx e GNU coreutils. Pare se faltar um arquivo, se uma checagem falhar ou se uma identidade não for a esperada. Guarde a saída junto com a decisão de aprovar. O [workflow manual de publicação](../../.github/workflows/release.yml) envia os arquivos como rascunho e publica uma imagem com o número da versão antes de alguém que mantém o projeto publicar o rascunho. Uma tag no registro de imagens, sozinha, não quer dizer que a versão foi aprovada.

## O programa

Ponha em `VERSION` o número da versão aprovada, sem o v do começo. Confira se HEAD é o commit que foi revisado à parte. O exemplo escolhe Linux amd64. Os outros alvos são Linux, Darwin e Windows em amd64 e arm64, com arquivos ZIP no Windows.

```bash
set -euo pipefail
: "${VERSION:?Set VERSION to the reviewed X.Y.Z}"
[[ $VERSION =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
repo=versatile-sh/mitoshi
tag="v$VERSION"
commit=$(git rev-parse HEAD)
test "$(git rev-parse "$tag^{commit}")" = "$commit"
workflow="$repo/.github/workflows/release.yml"
identity="https://github.com/$workflow@refs/tags/$tag"
issuer=https://token.actions.githubusercontent.com
policy=(-R "$repo" --signer-workflow "$workflow" --source-ref "refs/tags/$tag" --source-digest "$commit" --deny-self-hosted-runners)
prefix="mitoshi_$VERSION"
archive="${prefix}_linux_amd64.tar.gz"
bundle="${prefix}_provenance.sigstore.json"
mkdir "verify-$tag"
cd "verify-$tag"
gh release download "$tag" -R "$repo"
for file in checksums.txt "$archive"; do
  gh attestation verify "$file" "${policy[@]}" --bundle "$bundle"
  cosign verify-blob --bundle "$file.sigstore.json" --certificate-identity "$identity" \
    --certificate-oidc-issuer "$issuer" "$file"
done
sha256sum --check --strict checksums.txt
```

O manifesto conferido cobre seis arquivos, quatro SBOMs, os avisos de licença do Go para a versão inteira e, quando a versão as tem, as [declarações de vulnerabilidades](#vulnerability-statements). Cada arquivo traz o programa, a licença, o README, a política de segurança e os avisos de licença do Go para aquela plataforma. O pacote com a prova de origem cobre esses arquivos e o manifesto de hashes. Os pacotes do cosign, um por arquivo, são assinaturas separadas. Repita o laço para cada arquivo que você vai usar.

## O SBOM

O SBOM é a lista de tudo o que entra no programa. As listas do Go usam as informações dos módulos ligados no build e o manifesto do código copiado, nos seis alvos. As listas da parte web cobrem a árvore instalada de dependências do npm, com as ferramentas de desenvolvimento da máquina do build. Elas não dizem quais módulos sobram depois do empacotamento. Os atestados da imagem descrevem só os componentes do aplicativo. Revise à parte a imagem de base, que é distroless.

Confira a prova de origem de cada SBOM baixado e compare o conteúdo JSON dele com um predicado assinado para o mesmo alvo. Conferir só o tipo do predicado poderia aceitar a mesma lista duas vezes.

```bash
verify_sboms() {
  local subject=$1 kind predicate file
  for kind in spdx cdx; do
    predicate=https://cyclonedx.org/bom
    if [[ $kind == spdx ]]; then predicate=https://spdx.dev/Document/v2.3; fi
    gh attestation verify "$subject" "${policy[@]}" --predicate-type "$predicate" --format json > "verified-$kind.json"
    for file in "${prefix}_sbom.$kind.json" "${prefix}_web_sbom.$kind.json"; do
      gh attestation verify "$file" "${policy[@]}" --bundle "$bundle"
      jq -e --slurpfile expected "$file" 'any(.[]; .verificationResult.statement.predicate == $expected[0])' "verified-$kind.json"
    done
  done
}
verify_sboms "$archive"
jq '.packages[] | {name, versionInfo, licenseDeclared}' "${prefix}"*_sbom.spdx.json
jq '.components[] | {name, version, licenses}' "${prefix}"*_sbom.cdx.json
```

A versão aceita MIT, BSD-2-Clause, BSD-3-Clause, Apache-2.0 e ISC. Uma licença do npm desconhecida ou composta precisa de revisão e impede a publicação. No Go são conferidos os módulos ligados e os componentes copiados que estão registrados. Revise os resultados do OSV-Scanner para o go.mod e o arquivo de versões do pnpm, e os do govulncheck para o código e o executável de Linux amd64. Relate vulnerabilidades como diz o [SECURITY.md](../../SECURITY.md).

## Declarações de vulnerabilidades

Um analisador seu pode apontar uma vulnerabilidade em um componente que o Mitoshi traz, mas não usa de um jeito que importe. Quando as pessoas que mantêm o projeto conhecem uma no dia da publicação, a versão traz `mitoshi_$VERSION.openvex.json`, um documento [OpenVEX 0.2.0](https://github.com/openvex/spec) que diz, para cada uma, se a versão é afetada, por quê e o que fazer. Ele está no `checksums.txt` e na prova de origem. O Trivy e o Grype o leem com `--vex`. Quando uma versão não tem esse arquivo, nada era conhecido naquele dia.

```bash
vex="mitoshi_$VERSION.openvex.json"
if [[ -f $vex ]]; then
  gh attestation verify "$vex" "${policy[@]}" --bundle "$bundle"
  jq -r '.statements[] | [.vulnerability.name, .status, .products[0].subcomponents[0]["@id"], .impact_statement // .action_statement] | @tsv' "$vex"
fi
```

`tools/release/vex` escreve o documento. Ele junta o que o govulncheck provou com o grafo de chamadas da versão e o que uma pessoa avaliou em [`assessments.json`](../../tools/release/vex/assessments.json), com a evidência e a data. Uma avaliação vale para versões exatas de um componente, então ela acaba quando o componente muda. Uma vulnerabilidade que nenhum dos dois cobre impede a publicação.

Uma vulnerabilidade descoberta depois recebe uma nova revisão do mesmo documento. Os arquivos de uma versão publicada nunca são trocados, então a revisão entra em `docs/vex/` da `main`, com o mesmo nome e um `version` maior:

```bash
go run ./tools/release/vex -version "$VERSION" -epoch "$(git log -1 --format=%ct "v$VERSION")" -revision 2 -updated "$(date +%s)" \
  -out docs/vex -sbom "mitoshi_${VERSION}_sbom.cdx.json" -sbom "mitoshi_${VERSION}_web_sbom.cdx.json"
```

## A imagem de contêiner

Resolva uma vez a referência no registro. Compare o hash que resulta com o registro da versão e instale só o hash conferido.

```bash
image="ghcr.io/$repo"
digest=$(docker buildx imagetools inspect "$image:$VERSION" --format '{{.Manifest.Digest}}')
[[ $digest =~ ^sha256:[0-9a-f]{64}$ ]]
subject="$image@$digest"
cosign verify --certificate-identity "$identity" --certificate-oidc-issuer "$issuer" "$subject"
gh attestation verify "oci://$subject" "${policy[@]}"
verify_sboms "oci://$subject"
printf '%s\n' "$subject"
```

## Compile a versão você mesmo

O mesmo commit sempre dá os mesmos arquivos, SBOMs e avisos de licença, então você pode conferir se o que foi publicado veio do código que você revisou. Em Linux com Git, GNU tar, coreutils, zip, jq, Corepack, a versão do Go do `go.mod` e as versões do Node.js e do npm que a primeira linha imprime, em um clone que tem a tag:

```bash
jq -r '.metadata.tools[] | .name + " " + .version' "verify-v$VERSION/mitoshi_${VERSION}_web_sbom.cdx.json"
git checkout --detach "v$VERSION"
corepack enable
tools/release/reproduce.sh "$VERSION" "verify-v$VERSION/checksums.txt"
```

Isso compila a tag em uma pasta temporária e compara cada hash com a lista da versão. Termina com um erro quando um é diferente ou quando a versão tem um arquivo que o código não explica. O workflow de publicação faz o mesmo em um segundo runner antes de alguém publicar o rascunho. Em cada execução completa do CI, o job `reproducible` compila o commit duas vezes, em pastas com nomes e profundidades diferentes e com outro fuso horário, idioma e modo de arquivo, e compara as duas.

## A prova de origem SLSA

Use para este workflow o [gh attestation verify](https://cli.github.com/manual/gh_attestation_verify) de cima. O [comando do slsa-verifier para o GitHub](https://github.com/slsa-framework/slsa-verifier/blob/v2.7.1/README.md#verification-for-github-attest-build-provenance-attestations) só aceita alguns builders. A versão 2.7.1 deixa de fora o workflow deste repositório. O que se espera da checagem abaixo é que ela recuse esse builder. Se a conferência independente com essa ferramenta é obrigatória para você, mantenha a aprovação pendente. Nunca ponha no lugar a identidade de outro builder.

```bash
slsa-verifier verify-github-attestation --source-uri "github.com/$repo" \
  --builder-id "https://github.com/$workflow" --attestation-path "$bundle" "$archive"
```

O workflow define SOURCE_DATE_EPOCH pelo commit da tag, usa a versão do Go do go.mod, CGO_ENABLED=0, -trimpath e -buildvcs=false, e deixa iguais a ordem e as datas dentro dos arquivos. A imagem usa o arquivo de Linux amd64 que foi analisado. Os identificadores e as datas dos SBOMs do npm vêm do conteúdo deles e do commit. As assinaturas, os atestados e as declarações de vulnerabilidades são os únicos arquivos que outro build não dá de novo. O nível Build L3 continua sendo um [alvo](SECURITY-HOMOLOGATION.md), porque o build e a assinatura dependem da mesma confiança.
