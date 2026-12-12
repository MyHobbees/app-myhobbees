import { Fredoka_500Medium, Fredoka_600SemiBold } from '@expo-google-fonts/fredoka';
import { Hind_400Regular, Hind_500Medium, Hind_600SemiBold, Hind_700Bold } from '@expo-google-fonts/hind';
import { useFonts } from 'expo-font';
import { DarkTheme, DefaultTheme, Redirect, Stack, ThemeProvider, usePathname, useSegments } from 'expo-router';
import * as SplashScreen from 'expo-splash-screen';
import { useEffect } from 'react';
import { Platform, useColorScheme } from 'react-native';

import { Colors } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { registerServiceWorker } from '@/lib/register-service-worker';
import { useAuthHydrated, useAuthStore } from '@/stores/use-auth-store';
import { useDownloadsStore } from '@/stores/use-downloads-store';

SplashScreen.preventAutoHideAsync();

export default function RootLayout() {
  const colorScheme = useColorScheme();
  const desktop = useIsDesktop();
  const theme = Colors[colorScheme === 'dark' ? 'dark' : 'light'];
  const [fontsLoaded] = useFonts({
    Fredoka_500Medium,
    Fredoka_600SemiBold,
    Hind_400Regular,
    Hind_500Medium,
    Hind_600SemiBold,
    Hind_700Bold,
  });

  useEffect(() => {
    if (fontsLoaded) {
      SplashScreen.hideAsync();
    }
  }, [fontsLoaded]);

  const hydrated = useAuthHydrated();
  const token = useAuthStore((s) => s.token);
  const segments = useSegments();
  const pathname = usePathname();

  useEffect(() => {
    if (Platform.OS === 'web') registerServiceWorker();
  }, []);

  useEffect(() => {
    if (!hydrated || !token) return;
    void useDownloadsStore
      .getState()
      .load()
      .then(() => useDownloadsStore.getState().revalidate());
  }, [hydrated, token]);

  if (!fontsLoaded || !hydrated) {
    return null;
  }

  const needsLogin = !token && segments[0] !== '(auth)';

  return (
    <ThemeProvider value={colorScheme === 'dark' ? DarkTheme : DefaultTheme}>
      {needsLogin ? (
        <Redirect href={{ pathname: '/connexion', params: pathname && pathname !== '/' ? { next: pathname } : {} }} />
      ) : null}
      <Stack
        screenOptions={{
          headerTintColor: theme.brand,
          headerBackTitle: 'Retour',
          headerStyle: { backgroundColor: theme.background },
          headerTitleStyle: { color: theme.text },
          contentStyle: { backgroundColor: theme.background },
        }}>
        <Stack.Screen name="(auth)" options={{ headerShown: false }} />
        <Stack.Screen name="(tabs)" options={{ headerShown: false, title: 'Accueil' }} />
        <Stack.Screen name="tutorial/[id]" options={{ headerShown: false }} />
        <Stack.Screen name="box/[id]" options={{ headerShown: false }} />
        <Stack.Screen name="community/topic/[id]" options={{ title: 'Discussion' }} />
        <Stack.Screen
          name="community/new"
          options={
            desktop
              ? { presentation: 'transparentModal', headerShown: false, animation: 'fade', contentStyle: { backgroundColor: 'transparent' } }
              : { presentation: 'modal', title: 'Nouveau sujet' }
          }
        />
        <Stack.Screen name="telechargements" options={{ headerShown: false }} />
        <Stack.Screen name="notifications" options={{ presentation: 'modal', title: 'Notifications' }} />
        <Stack.Screen name="profile/edit" options={{ presentation: 'modal', title: 'Mes informations' }} />
      </Stack>
    </ThemeProvider>
  );
}
