package storage

// Object keys. Every key starts with its organization's id, so an object is
// never shared between tenants and an organization's files can be listed,
// exported or purged by prefix. Stored files are named by their SHA-256.

// UploadKey is where a client's multipart upload lands before processing.
func UploadKey(orgID, uploadID string) string { return "uploads/" + orgID + "/" + uploadID }

// MediaKey is a stored file: an original or a rendition.
func MediaKey(orgID, sha256 string) string { return "media/" + orgID + "/" + sha256 }

// ThumbKey is a JPEG preview for the consoles.
func ThumbKey(orgID, sha256 string) string { return "thumbs/" + orgID + "/" + sha256 + ".jpg" }
