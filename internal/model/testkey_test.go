package model

import "testing"

func TestOneTestHasOneKeyInEveryFormat(t *testing.T) {
	t.Parallel()
	for name, forms := range map[string][][]string{
		"pytest as a file and as a class": {
			{"tests/test_cart.py", "TestCart", "test_total[a-1]"}, {"tests.test_cart.TestCart", "test_total[a-1]"}, {"./tests/test_cart.py", "TestCart › test_total[a-1]"},
		},
		".NET with and without the class in the name": {{"Shop.CartTest", "Adds(a: 1, b: 2)"}, {"Shop.CartTest", "Shop.CartTest.Adds(a: 1, b: 2)"}},
		"a nested class of Java":                      {{"shop.CartTest$Inner", "adds()"}, {"shop.CartTest.Inner", "adds()"}},
		"Jest with titles and with one text":          {{"src/cart.test.ts", "cart", "discount", "never goes below zero"}, {"src/cart.test.ts", "cart discount never goes below zero"}},
		"Vitest titles in one text":                   {{"src/cart.test.ts", "cart > adds two"}, {"src\\cart.test.ts", "cart", "adds two"}},
		"RSpec as a file and as a class":              {{"spec/cart_spec.rb", "Cart adds"}, {"spec.cart_spec", "Cart adds"}},
		"no file":                                     {{"", "one", "two"}, {"", "one two"}},
	} {
		want := TestKey(forms[0][0], forms[0][1:]...)
		for _, f := range forms[1:] {
			if got := TestKey(f[0], f[1:]...); got != want || got == "" {
				t.Errorf("%s: %q has the key %q, want %q", name, f, got, want)
			}
		}
	}
	for _, other := range [][2]string{
		{TestKey("a", "is true when x > y"), TestKey("a", "is true when x < y")}, {TestKey("a/b.py", "c"), TestKey("a/b.py", "C")},
		{TestKey("shop.Cart", "adds"), TestKey("shop.Carts", "adds")}, {TestKey("cart", "cart"), TestKey("cart")},
	} {
		if other[0] == other[1] {
			t.Errorf("two tests share the key %q", other[0])
		}
	}
}

func BenchmarkTestKey(b *testing.B) {
	for b.Loop() {
		TestKey("src/features/cart/cart.test.ts", "cart", "discount", "never goes below zero")
	}
}
