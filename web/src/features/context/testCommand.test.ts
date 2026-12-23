import { describe, expect, it } from 'vite-plus/test'
import { testCommand, type TestPlace } from './testCommand'

const place = (
  framework: string,
  spec: string,
  title_path: string[],
  more: Partial<TestPlace> = {},
): TestPlace => ({
  framework,
  spec,
  title_path,
  project: '',
  line: 0,
  ...more,
})

const text = (...of: Parameters<typeof place>): string | undefined => testCommand(place(...of))?.text

describe('testCommand', () => {
  it('picks one Go test and each level of a subtest', () => {
    expect(text('go', 'example.com/shop/cart', ['TestTotal'])).toBe(
      "go test example.com/shop/cart -run '^TestTotal$'",
    )
    expect(text('go', 'example.com/shop/cart', ['TestTotal/two_prices_(eur)'])).toBe(
      String.raw`go test example.com/shop/cart -run '^TestTotal$/^two_prices_\(eur\)$'`,
    )
  })

  it('names a pytest test by its node, with nested classes', () => {
    expect(text('pytest', 'tests/test_cart.py', ['TestCart.TestNested', 'test_total'])).toBe(
      'pytest tests/test_cart.py::TestCart::TestNested::test_total',
    )
    expect(text('pytest', 'tests/test_cart.py', ['test_param[1]'])).toBe(
      "pytest 'tests/test_cart.py::test_param[1]'",
    )
  })

  it('takes a Playwright test by its line and project, else by its titles', () => {
    expect(
      text('playwright', 'e2e/cart.spec.ts', ['Cart', 'adds an item'], {
        line: 12,
        project: 'Mobile Safari',
      }),
    ).toBe("npx playwright test e2e/cart.spec.ts:12 '--project=Mobile Safari'")
    expect(text('playwright', 'e2e/cart.spec.ts', ['Cart', 'adds an item (1)'])).toBe(
      String.raw`npx playwright test e2e/cart.spec.ts -g 'Cart adds an item \(1\)'`,
    )
  })

  it('matches the full name in the JavaScript runners', () => {
    const titles = ['cart', 'discount', 'never goes below zero']
    expect(text('vitest', 'src/cart.test.ts', titles)).toBe(
      "npx vitest run src/cart.test.ts -t 'cart discount never goes below zero$'",
    )
    expect(text('jest', 'src/cart.test.ts', titles)).toBe(
      "npx jest src/cart.test.ts -t 'cart discount never goes below zero$'",
    )
    expect(text('mocha', 'test/cart.js', titles)).toBe(
      "npx mocha test/cart.js --grep '^cart discount never goes below zero$'",
    )
    expect(text('node', 'test/cart.test.js', titles)).toBe(
      "node --test '--test-name-pattern=cart discount never goes below zero$' test/cart.test.js",
    )
  })

  it('uses cargo for the unit tests of a module and nextest for a named binary', () => {
    expect(text('rust', 'tests::inner', ['adds'])).toBe('cargo test tests::inner::adds -- --exact')
    expect(text('rust', '', ['adds'])).toBe('cargo test adds -- --exact')
    expect(text('rust', 'shop::cart', ['adds'])).toBe(
      "cargo nextest run -E 'binary_id(=shop::cart) & test(=adds)'",
    )
  })

  it('tells Gradle from Maven by how they write a method', () => {
    expect(text('java', 'shop.CartTest', ['Inner', 'adds()'])).toBe(
      "./gradlew test --tests 'shop.CartTest$Inner.adds'",
    )
    expect(text('java', 'shop.LoginTest', ['signsIn(String)[1]'])).toBe(
      "mvn test '-Dtest=shop.LoginTest#signsIn'",
    )
    expect(testCommand(place('java', 'shop.LoginTest', ['[1] "ann"']))).toEqual({
      text: './gradlew test --tests shop.LoginTest',
      runs: 'file',
    })
  })

  it('names one test for .NET, RSpec, PHPUnit and Bats', () => {
    expect(text('dotnet', 'Shop.CartTest+Inner', ['SignsIn(name: "bob")'])).toBe(
      'dotnet test --filter FullyQualifiedName=Shop.CartTest+Inner.SignsIn',
    )
    expect(text('rspec', 'spec/cart_spec.rb', ["Cart doesn't break"])).toBe(
      String.raw`bundle exec rspec spec/cart_spec.rb -e 'Cart doesn'\''t break'`,
    )
    expect(text('rspec', 'spec/cart_spec.rb', ['Cart adds'], { line: 9 })).toBe(
      'bundle exec rspec spec/cart_spec.rb:9',
    )
    expect(text('phpunit', String.raw`Tests\CartTest`, ['testAdds with data set "a/b"'])).toBe(
      String.raw`vendor/bin/phpunit --filter '/^Tests\\CartTest::testAdds with data set "a\/b"$/'`,
    )
    expect(text('bats', 'test/cart.bats', ['adds a thing'])).toBe(
      "bats test/cart.bats --filter '^adds a thing$'",
    )
  })

  it('runs the whole file when the tool cannot pick a test or the file itself failed', () => {
    expect(testCommand(place('cypress', 'cypress/e2e/cart.cy.ts', ['Cart', 'adds']))).toEqual({
      text: 'npx cypress run --spec cypress/e2e/cart.cy.ts',
      runs: 'file',
    })
    expect(testCommand(place('vitest', 'src/broken.test.ts', ['(suite failed to run)']))).toEqual({
      text: 'npx vitest run src/broken.test.ts',
      runs: 'file',
    })
    expect(text('go', 'example.com/shop/broken', ['(build failed)'])).toBe('go test example.com/shop/broken')
  })

  it('has none for a report that names no tool or no file', () => {
    expect(testCommand(place('junit', 'shop.CartTest', ['adds']))).toBeNull()
    expect(testCommand(place('constructor', 'a', ['b']))).toBeNull()
    expect(testCommand(place('node', '', ['cart', 'adds']))).toBeNull()
  })

  it('never lets a name out of its quotes or a file pass for an option', () => {
    expect(text('go', 'example.com/shop', ["TestX/'; rm -rf ~ #"])).toBe(
      String.raw`go test example.com/shop -run '^TestX$/^'\''; rm -rf ~ #$'`,
    )
    expect(text('pytest', '--rootdir=/tmp', ['test_x'])).toBeUndefined()
  })
})
