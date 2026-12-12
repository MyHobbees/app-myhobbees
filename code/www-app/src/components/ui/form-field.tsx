import type { ComponentProps } from 'react';
import { StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { AppInput } from '@/components/ui/app-input';

type FormFieldProps = ComponentProps<typeof AppInput> & { label: string; hint?: string };

export function FormField({ label, hint, ...props }: FormFieldProps) {
  return (
    <View style={styles.field}>
      <ThemedText type="smallBold">
        {label}
        {hint ? <ThemedText type="small"> {hint}</ThemedText> : null}
      </ThemedText>
      <AppInput {...props} />
    </View>
  );
}

const styles = StyleSheet.create({
  field: {
    gap: 6,
  },
});
