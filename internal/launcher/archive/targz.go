package archive

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"io"
	"os"
)

// Each iterator step may buffer GNU long names, PAX records, and headers.
const (
	maxTarEntryMetadataBytes = 256 << 10
	maxTarMetadataBytes      = 64 << 20
)

var (
	errTarMetadataLimit      = errors.New("tar metadata limit exceeded")
	errArchiveExpansionLimit = errors.New("archive expansion limit exceeded")
)

// TarGzVisitor receives each parsed entry. The reader is limited to the
// current entry. Returning stop=true skips callbacks for later entries while
// the archive is still drained and its gzip trailer is verified.
type TarGzVisitor func(header *tar.Header, reader io.Reader) (stop bool, err error)

type boundedTarGzReader struct {
	decoder       io.Reader
	remaining     uint64
	inMetadata    bool
	stepRemaining uint64
}

func (r *boundedTarGzReader) beginMetadataStep(allowance uint64) {
	r.inMetadata = true
	r.stepRemaining = allowance
}

func (r *boundedTarGzReader) endMetadataStep(allowance uint64) uint64 {
	consumed := allowance - r.stepRemaining
	r.inMetadata = false
	r.stepRemaining = 0
	return consumed
}

func (r *boundedTarGzReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if r.inMetadata {
		if r.stepRemaining == 0 {
			return 0, errTarMetadataLimit
		}
		if uint64(len(p)) > r.stepRemaining {
			p = p[:int(r.stepRemaining)]
		}
	}
	n, err := readBounded(r.decoder, p, &r.remaining)
	if r.inMetadata && uint64(n) <= r.stepRemaining {
		r.stepRemaining -= uint64(n)
	}
	return n, err
}

func readBounded(reader io.Reader, p []byte, remaining *uint64) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if *remaining == 0 {
		var probe [1]byte
		n, err := reader.Read(probe[:])
		if n > 0 {
			return 0, errArchiveExpansionLimit
		}
		if err != nil {
			return 0, err
		}
		return 0, io.EOF
	}
	if uint64(len(p)) > *remaining {
		p = p[:int(*remaining)]
	}
	n, err := reader.Read(p)
	*remaining -= uint64(n)
	return n, err
}

func drainBounded(reader io.Reader) error {
	var buf [32 << 10]byte
	for {
		_, err := reader.Read(buf[:])
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// VisitTarGz parses a tar.gz archive with bounded decompression and tar
// metadata. Skipped entry payloads are drained, and the gzip trailer is
// verified before returning.
func VisitTarGz(archivePath string, limits Limits, visit TarGzVisitor) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return archiveError(err)
	}
	defer func() { _ = file.Close() }()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return archiveError(err)
	}
	gz.Multistream(false)
	stream := &boundedTarGzReader{decoder: gz, remaining: limits.TotalBytes}
	reader := tar.NewReader(stream)
	budget := newOutputBudget(limits)
	remainingMetadata := uint64(maxTarMetadataBytes)
	stopped := false

	for {
		allowance := remainingMetadata
		if allowance > maxTarEntryMetadataBytes {
			allowance = maxTarEntryMetadataBytes
		}
		stream.beginMetadataStep(allowance)
		header, nextErr := reader.Next()
		remainingMetadata -= stream.endMetadataStep(allowance)
		if nextErr != nil {
			if errors.Is(nextErr, io.EOF) {
				break
			}
			return archiveError(nextErr)
		}
		if header == nil {
			return archivePathError("tar archive returned an empty header")
		}
		if header.Size < 0 {
			return archivePathError("tar entry has a negative size")
		}
		// Sparse entries can declare a logical size larger than their data.
		if err := budget.reserve(uint64(header.Size)); err != nil {
			return err
		}
		if !stopped && visit != nil {
			stop, visitErr := visit(header, reader)
			if visitErr != nil {
				return visitErr
			}
			if stop {
				stopped = true
			}
		}
		if err := drainBounded(reader); err != nil {
			return archiveError(err)
		}
	}
	if err := drainBounded(stream); err != nil {
		return archiveError(err)
	}
	if err := gz.Close(); err != nil {
		return archiveError(err)
	}
	return nil
}

func tarEntryNames(archivePath string, limits Limits) ([]string, error) {
	names := make([]string, 0)
	err := VisitTarGz(archivePath, limits, func(header *tar.Header, _ io.Reader) (bool, error) {
		names = append(names, header.Name)
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	return names, nil
}
