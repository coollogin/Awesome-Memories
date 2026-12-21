package metadata_test

import (
	"os"
	"testing"
	"time"

	"github.com/photoview/photoview/api/metadata"
	"github.com/stretchr/testify/require"
)

func TestParseXMPMultilingualFixture(t *testing.T) {
	data, err := os.ReadFile("testdata/multilingual.xmp")
	require.NoError(t, err)

	snapshot, err := metadata.ParseXMP(data, metadata.SourceSidecarXMP)
	require.NoError(t, err)

	require.Equal(t, metadata.SourceSidecarXMP, snapshot.Source)
	require.True(t, snapshot.Present)
	require.Equal(t, []string{"alpha", "beta"}, snapshot.Tags)
	require.Equal(t, []metadata.Description{
		{Lang: "x-default", Text: "Default text"},
		{Lang: "ru", Text: "Русский текст"},
		{Lang: "en", Text: "English text"},
	}, snapshot.Descriptions)

	wantDate := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	require.NotNil(t, snapshot.MetadataDate)
	require.True(t, snapshot.MetadataDate.Equal(wantDate))
}

func TestParseXMPElementMetadataDateSequenceAndArbitraryPrefixes(t *testing.T) {
	data := []byte(`<x:xmpmeta xmlns:x="adobe:ns:meta/">
  <r:RDF xmlns:r="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
    <r:Description r:about=""
      xmlns:d="http://purl.org/dc/elements/1.1/"
      xmlns:m="http://ns.adobe.com/xap/1.0/">
      <d:subject>
        <r:Seq>
          <r:li>first</r:li>
          <r:li>second</r:li>
        </r:Seq>
      </d:subject>
      <d:description>
        <r:Alt>
          <r:li xml:lang="ru">Текст</r:li>
        </r:Alt>
      </d:description>
      <m:MetadataDate>2026-12-16T12:00:00+03:00</m:MetadataDate>
    </r:Description>
  </r:RDF>
</x:xmpmeta>`)

	snapshot, err := metadata.ParseXMP(data, metadata.SourceEmbeddedXMP)
	require.NoError(t, err)
	require.Equal(t, []string{"first", "second"}, snapshot.Tags)
	require.Equal(t, []metadata.Description{{Lang: "ru", Text: "Текст"}}, snapshot.Descriptions)
	require.NotNil(t, snapshot.MetadataDate)
	require.True(t, snapshot.MetadataDate.Equal(time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)))
}

func TestParseXMPKeepsRawLanguagesAndInvalidDateIsIgnored(t *testing.T) {
	data, err := os.ReadFile("testdata/missing_lang.xmp")
	require.NoError(t, err)
	snapshot, err := metadata.ParseXMP(data, metadata.SourceEmbeddedXMP)
	require.NoError(t, err)
	require.Equal(t, []metadata.Description{
		{Lang: "", Text: "No language"},
		{Lang: "en_US", Text: "Invalid language"},
	}, snapshot.Descriptions)

	data, err = os.ReadFile("testdata/invalid_date.xmp")
	require.NoError(t, err)
	snapshot, err = metadata.ParseXMP(data, metadata.SourceEmbeddedXMP)
	require.NoError(t, err)
	require.Nil(t, snapshot.MetadataDate)
}

func TestParseXMPMalformedOrNonUTF8Fails(t *testing.T) {
	_, err := metadata.ParseXMP([]byte(`<x:xmpmeta><rdf:RDF></x:xmpmeta>`), metadata.SourceEmbeddedXMP)
	require.Error(t, err)

	_, err = metadata.ParseXMP([]byte{0xff, 0xfe, 0x00, 0x41}, metadata.SourceEmbeddedXMP)
	require.Error(t, err)
}

func TestParseXMPEmptyIsValidEmptySnapshot(t *testing.T) {
	snapshot, err := metadata.ParseXMP(nil, metadata.SourceEmbeddedXMP)
	require.NoError(t, err)
	require.Equal(t, metadata.SourceEmbeddedXMP, snapshot.Source)
	require.True(t, snapshot.Present)
	require.Empty(t, snapshot.Tags)
	require.Empty(t, snapshot.Descriptions)
	require.Nil(t, snapshot.MetadataDate)
}

func TestParseXMPIgnoresUnrelatedLists(t *testing.T) {
	data := []byte(`<x:xmpmeta xmlns:x="adobe:ns:meta/">
  <rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
    <rdf:Description rdf:about="" xmlns:foo="https://example.invalid/ns/">
      <foo:items><rdf:Bag><rdf:li>ignored</rdf:li></rdf:Bag></foo:items>
    </rdf:Description>
  </rdf:RDF>
</x:xmpmeta>`)

	snapshot, err := metadata.ParseXMP(data, metadata.SourceEmbeddedXMP)
	require.NoError(t, err)
	require.Empty(t, snapshot.Tags)
	require.Empty(t, snapshot.Descriptions)
}
