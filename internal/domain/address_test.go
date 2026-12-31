package domain

import "testing"

func TestAddressKey(t *testing.T) {
	a := AddressKey("г. Примерск, ул. Тестовая, д. 42, кв. 105")
	if a == "" {
		t.Fatal("empty")
	}
	for _, v := range []string{"Примерск г, Тестовая ул, 42, 105", "123456, г Примерск, улица Тестовая, дом 42, квартира 105", "ул Тестовая, д. 42, кв. 105, Примерск г."} {
		if AddressKey(v) != a {
			t.Fatal("equivalence", v)
		}
	}
	for _, v := range []string{"г. Примерск, ул. Тестовая, 42, 106", "г. Примерск, ул. Тестовая, 42, пом. 105", "г. Примерск, ул. Тестовая, 42, 105Н", "г. Примерск, ул. Тестовая, 42, корпус 2, кв. 105", "ул. Тестовая, 42, 105"} {
		if AddressKey(v) == a {
			t.Fatal("collision", v)
		}
	}
}
