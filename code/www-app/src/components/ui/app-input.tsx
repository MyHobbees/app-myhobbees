import { useState } from 'react';
import { StyleSheet, TextInput, type TextInputProps } from 'react-native';

import { Control, Fonts, Radius, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';

type AppInputProps = TextInputProps & {
  tone?: 'white' | 'cream';
  radius?: number;
};

export function AppInput({ style, multiline, tone = 'white', radius, editable, ...props }: AppInputProps) {
  const theme = useTheme();
  const [focused, setFocused] = useState(false);

  return (
    <TextInput
      placeholderTextColor={theme.textSecondary}
      multiline={multiline}
      editable={editable}
      onFocus={() => setFocused(true)}
      onBlur={() => setFocused(false)}
      style={[
        styles.input,
        {
          backgroundColor: tone === 'cream' ? theme.background : theme.backgroundElement,
          color: theme.text,
          borderColor: focused ? theme.text : theme.outline,
        },
        multiline && styles.multiline,
        radius !== undefined && { borderRadius: radius },
        editable === false && styles.readonly,
        style,
      ]}
      {...props}
    />
  );
}

const styles = StyleSheet.create({
  input: {
    minHeight: Control.searchHeight,
    borderRadius: Radius.card,
    borderWidth: 1,
    paddingHorizontal: Spacing.three,
    paddingVertical: Spacing.two,
    fontFamily: Fonts.sans,
    fontSize: 14,
  },
  multiline: {
    minHeight: 120,
    paddingVertical: 12,
    textAlignVertical: 'top',
    lineHeight: 20,
  },
  readonly: {
    opacity: 0.6,
  },
});
