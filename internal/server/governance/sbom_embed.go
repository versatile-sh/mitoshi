//go:build sbom

package governance

import _ "embed"

//go:embed sbom.cdx.json
var sbomJSON []byte

func init() { embeddedSBOM = sbomJSON }
