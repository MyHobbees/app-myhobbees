import { useState } from 'react';
import { StyleSheet, TextInput, View, type TextInputProps } from 'react-native';

import { CText } from '@/components/community/c-text';
import { CommunityColors, CommunityFonts, CommunityRadius } from '@/constants/community-style';

type CInputProps = TextInputProps & {
  tone?: 'white' | 'cream';
  radius?: number;
};

export function CInput({ style, multiline, tone = 'white', radius, editable, ...props }: CInputProps) {
  const [focused, setFocused] = useState(false);

  return (
    <TextInput
      placeholderTextColor="rgba(0,0,0,0.5)"
      multiline={multiline}
      editable={editable}
      onFocus={() => setFocused(true)}
      onBlur={() => setFocused(false)}
      style={[
        styles.input,
        {
          backgroundColor: tone === 'cream' ? CommunityColors.cream : CommunityColors.white,
          borderColor: focused ? CommunityColors.ink : CommunityColors.yellow500,
        },
        multiline ? styles.multiline : styles.single,
        radius !== undefined && { borderRadius: radius },
        editable === false && styles.readonly,
        style,
      ]}
      {...props}
    />
  );
}

type FormFieldProps = CInputProps & { label: string; hint?: string };

export function FormField({ label, hint, ...props }: FormFieldProps) {
  return (
    <View style={styles.field}>
      <CText variant="smallStrong">
        {label}
        {hint ? <CText variant="small"> {hint}</CText> : null}
      </CText>
      <CInput {...props} />
    </View>
  );
}

const styles = StyleSheet.create({
  field: {
    gap: 6,
  },
  input: {
    borderWidth: 1,
    borderRadius: CommunityRadius.input,
    paddingHorizontal: 14,
    fontFamily: CommunityFonts.body,
    fontSize: 14,
    color: CommunityColors.ink,
  },
  single: {
    height: 44,
  },
  multiline: {
    paddingVertical: 12,
    minHeight: 110,
    textAlignVertical: 'top',
    lineHeight: 20,
  },
  readonly: {
    opacity: 0.6,
  },
});
