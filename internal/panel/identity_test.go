package panel

import "testing"

func TestStableSourceIDIgnoresURLAndRowID(t *testing.T) {
	a := Stream{Name:"Globo HD", URL:"https://old.example/live", Category:"Brasil", TVGID:"globo.br"}
	b := Stream{Name:"Globo HD", URL:"https://new.example/live", Category:"Brasil", TVGID:"globo.br"}
	ia, err := StableSourceID(a); if err != nil { t.Fatal(err) }
	ib, err := StableSourceID(b); if err != nil { t.Fatal(err) }
	if ia != ib { t.Fatalf("identity changed with URL: %s != %s", ia, ib) }
}

func TestStableSourceIDUsesNormalizedFallback(t *testing.T) {
	a := Stream{Name:"  Canal   Teste ", Category:" Brasil "}
	b := Stream{Name:"canal teste", Category:"brasil"}
	ia, err := StableSourceID(a); if err != nil { t.Fatal(err) }
	ib, err := StableSourceID(b); if err != nil { t.Fatal(err) }
	if ia != ib { t.Fatalf("normalized identity differs: %s != %s", ia, ib) }
}

func TestValidateStableIDsRejectsDuplicateIdentity(t *testing.T) {
	streams := []Stream{{Name:"Canal",Category:"Brasil"},{Name:" Canal ",Category:"brasil"}}
	if err := ValidateStableIDs(streams); err == nil { t.Fatal("expected identity collision") }
}

func TestStableSourceIDRequiresIdentityMaterial(t *testing.T) {
	if _, err := StableSourceID(Stream{Name:"Canal"}); err == nil { t.Fatal("expected missing category/TVG ID error") }
}
