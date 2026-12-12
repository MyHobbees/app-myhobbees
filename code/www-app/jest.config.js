module.exports = {
  testEnvironment: 'node',
  testMatch: ['**/__tests__/**/*.test.ts'],
  transform: {
    '^.+\\.[jt]sx?$': ['babel-jest', { presets: ['babel-preset-expo'] }],
  },
  moduleNameMapper: {
    '^expo/virtual/env$': '<rootDir>/jest.env-stub.js',
    '^@/(.*)$': '<rootDir>/src/$1',
  },
};
