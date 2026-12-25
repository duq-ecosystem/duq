// The template of a commit message, checked on every commit of a pull request and of a merge group. Its text for a
// person is the section "Commit messages" of AGENTS.md; the types that release are read by the job release of ci.yaml.
const releasing = ['feat', 'improve', 'fix'];
const silent = ['refactor', 'test', 'docs', 'spec', 'ci', 'build', 'chore'];
const template =
  'the template is "<type>(<change>): <sentence>", the type one of ' + [...releasing, ...silent].join(', ') +
  '; a commit of the type feat (a new capability), improve (a capability improved) or fix (a defect fixed) is ' +
  'released, and its body is the note Duq tells its owner: see AGENTS.md, section "Commit messages"';

// The body of a message without its trailers, the lines "Key: value" of its last paragraph.
const note = (body) => {
  const paragraphs = (body ?? '').trim().split(/\n\s*\n/);
  if (paragraphs.at(-1).split('\n').every((line) => /^[A-Za-z-]+: /.test(line))) {
    paragraphs.pop();
  }
  return paragraphs.join('\n\n').trim();
};

export default {
  helpUrl: template,
  plugins: [
    {
      rules: {
        'note-of-a-release': ({type, body}) => [
          !releasing.includes(type) || note(body) !== '',
          'a commit of the type feat, improve or fix tells in its body what the person who talks to Duq notices',
        ],
      },
    },
  ],
  rules: {
    'type-empty': [2, 'never'],
    'type-enum': [2, 'always', [...releasing, ...silent]],
    'scope-empty': [2, 'never'],
    'subject-empty': [2, 'never'],
    'note-of-a-release': [2, 'always'],
  },
};
