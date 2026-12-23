# Versões

<!-- description: Ainda não há uma versão publicada: como instalar hoje a partir do código e o que cada versão vai trazer para você conferir. -->

**Nenhuma versão foi publicada ainda.** Hoje não há número de versão, nem download, nem hash para conferir. Esta página diz o que você pode fazer agora e o que o processo de publicação foi feito para entregar quando existir uma tag.

## Instale hoje a partir do código

O instalador percebe que não há uma versão publicada, baixa o código mais novo da `main` e o compila na sua máquina: primeiro as páginas do painel, depois o programa. Ele precisa do Go 1.21 ou mais novo, que busca sozinho a versão de que precisa, do Node 22.18 ou mais novo, de `curl` ou `wget` e de `tar`. Nunca precisa de sudo. Funciona em Linux e macOS, em amd64 e arm64.

```sh
curl -fsSL https://mitoshi.versatile.sh/install | sh
mitoshi version
```

Ele instala em `~/.local/bin` (`-b <dir>` ou `MITOSHI_INSTALL_DIR` muda isso), e `mitoshi version` diz qual commit foi compilado. Para compilar à mão ou em um contêiner, veja [outras formas de instalar](02-quick-start-local.md#other-ways-to-install-it).

Um programa compilado da `main` não é uma versão revisada: não tem número, hash nem prova de origem. A action do sampler se comporta do mesmo jeito: `setup-go: "true"` a compila a partir do código, e `version: X.Y.Z` só funciona quando existir uma versão.

## O que uma versão vai trazer

Este é o desenho do workflow de publicação (`.github/workflows/release.yml`) e do procedimento em [conferir uma versão](../VERIFY.md). Nada foi publicado, e nenhuma versão foi conferida.

- **As versões** são tags `vX.Y.Z`. Os arquivos se chamam `mitoshi_<version>_<os>_<arch>.tar.gz`, com ZIP no Windows, para Linux, macOS e Windows em amd64 e arm64.
- **Hashes**: um `checksums.txt` com o SHA-256 de cada arquivo. O instalador confere com ele o arquivo que baixa.
- **Atestados**: a prova de origem do build, que você confere com `gh attestation verify`, ligada ao workflow de publicação e à tag, mais assinaturas do Sigstore, que você confere com `cosign`.
- **SBOMs** (listas de tudo o que entra no programa) em SPDX e CycloneDX, para a parte em Go e a parte web.
- **Uma imagem de contêiner**, conferida pelo hash, quando uma for publicada. Nenhuma existe ainda, então os caminhos com Docker e Helm do [guia de deploy](../DEPLOY.md) compilam a partir de um clone.
- **Uma publicação à mão**: o workflow só roda quando alguém que mantém o projeto o inicia, e essa pessoa revisa os arquivos do rascunho antes de publicar.

## Confira, quando existir uma versão

O instalador confere o SHA-256 por você e, quando o `gh` está instalado e conectado, também o atestado. Para conferir à mão, siga [conferir uma versão](../VERIFY.md). A página cobre o programa, os SBOMs, a imagem de contêiner e a prova de origem SLSA, com comandos que você roda a partir de um checkout limpo da tag. Se um arquivo falta ou uma checagem falha, não instale.

## Lista de mudanças

Não há uma lista de mudanças até a primeira versão. Depois dela, cada versão lista o que mudou nas notas da release no GitHub.

## Licença

O Mitoshi tem a licença MIT ([LICENSE](https://github.com/versatile-sh/mitoshi/blob/main/LICENSE)). As dependências diretas revisadas estão em [dependências](../DEPENDENCIES.md).
