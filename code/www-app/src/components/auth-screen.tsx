import { StyleSheet, View } from 'react-native';

import { Screen } from '@/components/screen';
import { ThemedText } from '@/components/themed-text';
import { Spacing } from '@/constants/theme';

type AuthScreenProps = {
  title: string;
  subtitle?: string;
  error?: string | null;
  notice?: string | null;
  children: React.ReactNode;
};

export function AuthScreen({ title, subtitle, error, notice, children }: AuthScreenProps) {
  return (
    <Screen withTabInset={false}>
      <View style={styles.header}>
        <ThemedText type="title">{title}</ThemedText>
        {subtitle ? (
          <ThemedText type="small" themeColor="textSecondary">
            {subtitle}
          </ThemedText>
        ) : null}
      </View>
      {notice ? <ThemedText type="smallBold" themeColor="success">{notice}</ThemedText> : null}
      {error ? <ThemedText type="smallBold" themeColor="brandDeep">{error}</ThemedText> : null}
      <View style={styles.form}>{children}</View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  header: { gap: Spacing.two, paddingTop: Spacing.five },
  form: { gap: Spacing.three },
});
