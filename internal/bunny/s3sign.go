package bunny

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"
)

type S3Signer struct {
	accessKey string
	secretKey string
	endpoint  string
	zone      string
	region    string
}

func NewS3Signer(accessKey, secretKey, zone, region string) *S3Signer {
	if region == "" {
		region = "la"
	}
	return &S3Signer{
		accessKey: accessKey,
		secretKey: secretKey,
		endpoint:  fmt.Sprintf("https://%s-s3.storage.bunnycdn.com", region),
		zone:      zone,
		region:    region,
	}
}

// PresignPUT returns a presigned S3 PUT URL valid for the given duration.
// path should be like "f/<id>/<filename>".
func (s *S3Signer) PresignPUT(path string, contentType string, ttl time.Duration) string {
	now := time.Now().UTC()
	date := now.Format("20060102")
	amzDate := now.Format("20060102T150405Z")
	expires := int(ttl.Seconds())

	objectPath := "/" + s.zone + "/" + path

	credScope := date + "/" + s.region + "/s3/aws4_request"
	credential := s.accessKey + "/" + credScope

	params := url.Values{}
	params.Set("X-Amz-Algorithm", "AWS4-HMAC-SHA256")
	params.Set("X-Amz-Credential", credential)
	params.Set("X-Amz-Date", amzDate)
	params.Set("X-Amz-Expires", fmt.Sprintf("%d", expires))
	params.Set("X-Amz-SignedHeaders", "content-type;host")

	parsedEndpoint, _ := url.Parse(s.endpoint)
	host := parsedEndpoint.Host

	canonicalQueryString := sortedEncode(params)
	canonicalHeaders := "content-type:" + contentType + "\n" + "host:" + host + "\n"
	signedHeaders := "content-type;host"

	canonicalRequest := strings.Join([]string{
		"PUT",
		objectPath,
		canonicalQueryString,
		canonicalHeaders,
		signedHeaders,
		"UNSIGNED-PAYLOAD",
	}, "\n")

	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		credScope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	sigKey := deriveSigningKey(s.secretKey, date, s.region, "s3")
	signature := hex.EncodeToString(hmacSHA256(sigKey, []byte(stringToSign)))

	params.Set("X-Amz-Signature", signature)

	return s.endpoint + objectPath + "?" + sortedEncode(params)
}

func sortedEncode(v url.Values) string {
	keys := make([]string, 0, len(v))
	for k := range v {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, url.QueryEscape(k)+"="+url.QueryEscape(v.Get(k)))
	}
	return strings.Join(parts, "&")
}

func sha256Hex(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func hmacSHA256(key, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(data)
	return h.Sum(nil)
}

func deriveSigningKey(secret, date, region, service string) []byte {
	k := hmacSHA256([]byte("AWS4"+secret), []byte(date))
	k = hmacSHA256(k, []byte(region))
	k = hmacSHA256(k, []byte(service))
	k = hmacSHA256(k, []byte("aws4_request"))
	return k
}
