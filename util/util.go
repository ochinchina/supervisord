package util

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"os"
	"slices"
)

// HasAllElements returns true if the array arr1 contains all elements of array arr2
func HasAllElements(arr1 []any, arr2 []any) bool {
	for _, e2 := range arr2 {
		if !slices.Contains(arr1, e2) {
			return false
		}
	}
	return true
}

// StringArrayToInterfacArray converts []string to []interface
func StringArrayToInterfacArray(arr []string) []any {
	result := make([]any, 0)
	for _, s := range arr {
		result = append(result, s)
	}
	return result
}

// Sub returns all the element in arr1 but not in arr2
func Sub(arr1 []string, arr2 []string) []string {
	result := make([]string, 0)
	for _, s := range arr1 {
		exist := false
		for _, s2 := range arr2 {
			if s == s2 {
				exist = true
			}
		}
		if !exist {
			result = append(result, s)
		}
	}
	return result
}

// IsSameStringArray returns true if arr1 and arr2 has exactly same elements without order care
func IsSameStringArray(arr1 []string, arr2 []string) bool {
	if len(arr1) != len(arr2) {
		return false
	}
	for _, s := range arr1 {
		exist := slices.Contains(arr2, s)
		if !exist {
			return false
		}
	}
	return true
}

// LoadCACert loads the CA certificate from the specified file and returns a certificate pool
// Arguments:
// caCertFile - path to the CA certificate file
// Return:
// *x509.CertPool - the certificate pool containing the CA certificate
// error - any error that occurred while loading the certificate
func LoadCACert(caCertFile string) (*x509.CertPool, error) {
	cert, err := os.ReadFile(caCertFile)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(cert) {
		return nil, fmt.Errorf("failed to append CA certificate")
	}
	return pool, nil
}

// CreateHttpClient creates an HTTP client with the specified CA certificate
// Arguments:
// caCertFile - path to the CA certificate file
// keyFile - path to the private key file
// certFile - path to the certificate file
// serverName - the name of the server to connect to
// Return:
// *http.Client - the HTTP client
func CreateHttpClient(caCertFile string, keyFile string, certFile string, serverName string) *http.Client {
	// if the caCertFile is not empty, load it and create a https client
	pool, err := LoadCACert(caCertFile)
	if err != nil {
		return &http.Client{}
	}

	transport := http.Transport{
		TLSClientConfig: &tls.Config{
			RootCAs: pool,
		},
	}
	if serverName != "" {
		transport.TLSClientConfig.ServerName = serverName
	}

	// Load client certificate + key for mTLS
	clientCert, err := tls.LoadX509KeyPair(certFile, keyFile)

	// if load client certificate successfully
	if err == nil {
		transport.TLSClientConfig.Certificates = []tls.Certificate{clientCert}

	}
	return &http.Client{Transport: &transport}

}

// IsRegularFile returns true if the specified path is a regular file
// Arguments:
// path - the path to the file to check
// Return:
// bool - true if the specified path is a regular file
func IsRegularFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.Mode().IsRegular()
}

func ToTLSVersion(version string) uint16 {
	switch version {
	case "TLSv1.0":
		return tls.VersionTLS10
	case "TLSv1.1":
		return tls.VersionTLS11
	case "TLSv1.2":
		return tls.VersionTLS12
	case "TLSv1.3":
		return tls.VersionTLS13
	default:
		return tls.VersionTLS12
	}
}

func ToClientAuth(clientAuth bool) tls.ClientAuthType {
	if clientAuth {
		return tls.RequireAndVerifyClientCert
	}
	return tls.NoClientCert
}
