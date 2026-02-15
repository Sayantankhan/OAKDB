package page

import "oakdb/pkg/common"

type Page interface {
	GetPageId() common.PageID
	GetPageType() common.PageType

	// WAL
	GetLSN() common.LSN
	SetLSN(lsn common.LSN)

	IsDirty() bool

	// SetDirty marks the page as dirty or clean.
	SetDirty(dirty bool)

	// GetFlags returns the page flags.
	GetFlags() common.PageFlags

	// SetFlags updates the page flags.
	SetFlags(flags common.PageFlags)

	// ComputeChecksum calculates the CRC32 checksum of the page.
	// Returns the checksum value.
	ComputeChecksum() uint32

	// VerifyChecksum checks if the page's stored checksum matches the computed checksum.
	// Returns an error if the checksums don't match (data corruption).
	VerifyChecksum() error

	// Marshal serializes the page to bytes for writing to disk.
	// Returns the byte array representing the entire page (8KB).
	Marshal() ([]byte, error)

	// Unmarshal deserializes bytes from disk into the page structure.
	// Returns an error if the data is invalid or corrupted.
	Unmarshal(data []byte) error

	// GetData returns the raw data section of the page.
	// This is the area between the header and special space.
	GetData() []byte

	// GetHeader returns the raw header bytes.
	// Includes both common header and type-specific header.
	GetHeader() []byte

	// GetSpecial returns the special space bytes.
	// Used by index pages for sibling pointers, etc.
	GetSpecial() []byte

	// Reset clears the page to an empty state.
	// Preserves PageID and PageType, but clears all data.
	Reset()
}
