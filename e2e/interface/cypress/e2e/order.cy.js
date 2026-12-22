describe('an order', () => {
  it('is paid', () => {
    cy.visit('/orders/7')
    cy.contains('button', 'Pay').click()
    cy.contains('button', 'Paid').should('be.visible')
  })

  it('is rated', () => {
    cy.visit('/orders/1042')
    cy.get('iframe').its('0.contentDocument.body').find('button').click()
    cy.get('iframe').its('0.contentDocument.body').find('button').should('have.text', 'Thank you')
    cy.get('x-feedback').shadow().contains('button', 'Give feedback').click()
  })
})
