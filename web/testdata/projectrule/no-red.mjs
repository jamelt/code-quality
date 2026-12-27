// A project rule for the tests: every string literal equal to its word option
// is a finding.
export default {
  meta: { type: 'suggestion', schema: [{ type: 'object', properties: { word: { type: 'string' } }, required: ['word'] }] },
  create(context) {
    const { word } = context.options[0]
    return {
      Literal(node) {
        if (node.value === word) context.report({ node, message: `acme/no-red: ${word}, use a token` })
      },
    }
  },
}
