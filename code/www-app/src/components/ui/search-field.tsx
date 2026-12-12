import { Search } from 'lucide-react-native';
import { StyleSheet, TextInput, View, type StyleProp, type ViewStyle } from 'react-native';

import { Control, Fonts, Radius } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';

type SearchFieldProps = {
  value: string;
  onChangeText: (value: string) => void;
  placeholder?: string;
  label: string;
  style?: StyleProp<ViewStyle>;
};

export function SearchField({ value, onChangeText, placeholder, label, style }: SearchFieldProps) {
  const theme = useTheme();

  return (
    <View style={[styles.field, { backgroundColor: theme.backgroundElement, borderColor: theme.outline }, style]}>
      <Search size={Control.iconSize} color={theme.text} />
      <TextInput
        accessibilityLabel={label}
        value={value}
        onChangeText={onChangeText}
        placeholder={placeholder}
        placeholderTextColor={theme.textSecondary}
        returnKeyType="search"
        autoCapitalize="none"
        autoCorrect={false}
        style={[styles.input, { color: theme.text }]}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  field: {
    height: Control.searchHeight,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    paddingHorizontal: 14,
    borderRadius: Radius.full,
    borderWidth: 1,
  },
  input: {
    flex: 1,
    minWidth: 0,
    fontFamily: Fonts.sans,
    fontSize: 14,
    padding: 0,
  },
});
