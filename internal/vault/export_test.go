package vault

// KEKForTest pozwala zewnętrznym testom porównać wyprowadzony klucz z samym KEK-iem.
func (v *Vault) KEKForTest() []byte { return v.kek }
