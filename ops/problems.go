package ops

import "github.com/ZhijieGears/template/gen"

// ogen v1.27.0 generates no constants for an x-extensible-enum.
const (
	ProblemNotPackage   gen.ProblemCode = "not_package"
	ProblemEncrypted    gen.ProblemCode = "encrypted"
	ProblemLegacy       gen.ProblemCode = "legacy"
	ProblemKind         gen.ProblemCode = "kind"
	ProblemTooLarge     gen.ProblemCode = "too_large"
	ProblemTooManyParts gen.ProblemCode = "too_many_parts"
	ProblemRatio        gen.ProblemCode = "ratio"
	ProblemPartName     gen.ProblemCode = "part_name"
	ProblemDTD          gen.ProblemCode = "dtd"
	ProblemMalformed    gen.ProblemCode = "malformed"
	ProblemTag          gen.ProblemCode = "tag"
	ProblemSection      gen.ProblemCode = "section"
	ProblemValue        gen.ProblemCode = "value"
	ProblemImage        gen.ProblemCode = "image"
	ProblemChar         gen.ProblemCode = "char"
	ProblemIterations   gen.ProblemCode = "iterations"
	ProblemDepth        gen.ProblemCode = "depth"
	ProblemOutput       gen.ProblemCode = "output_bytes"
	ProblemTime         gen.ProblemCode = "time"
)

var Problems = []gen.ProblemCode{
	ProblemNotPackage, ProblemEncrypted, ProblemLegacy, ProblemKind, ProblemTooLarge, ProblemTooManyParts, ProblemRatio,
	ProblemPartName, ProblemDTD, ProblemMalformed, ProblemTag, ProblemSection, ProblemValue, ProblemImage, ProblemChar,
	ProblemIterations, ProblemDepth, ProblemOutput, ProblemTime,
}

type RequestError struct{ Detail string }

func (e *RequestError) Error() string { return e.Detail }
