import { StatusBar } from 'expo-status-bar'
import { SafeAreaView, ScrollView, StyleSheet, Text, View } from 'react-native'

const checks = [
  'Up to 20 tracked searches per user',
  'One-way or round-trip itineraries',
  'Flex dates from exact date to +/- 3 days',
  'Airline include and exclude lists',
  'Daily price scans with email and SMS alerts',
]

export default function App() {
  return (
    <SafeAreaView style={styles.safeArea}>
      <StatusBar style="dark" />
      <ScrollView contentContainerStyle={styles.container}>
        <Text style={styles.kicker}>Flight price tracker</Text>
        <Text style={styles.title}>FlightScan for Android</Text>
        <Text style={styles.subtitle}>
          This mobile shell is ready to evolve into the user-facing experience for fare alerts,
          watchlists, and notification preferences.
        </Text>

        <View style={styles.heroCard}>
          <Text style={styles.heroTitle}>Daily workflow</Text>
          <Text style={styles.heroCopy}>
            Users define routes and preferences in the app. Railway-hosted workers scan fares daily,
            then ClickSend and Gmail notify them when prices improve.
          </Text>
        </View>

        <View style={styles.list}>
          {checks.map((item) => (
            <View key={item} style={styles.listItem}>
              <Text style={styles.bullet}>•</Text>
              <Text style={styles.listText}>{item}</Text>
            </View>
          ))}
        </View>
      </ScrollView>
    </SafeAreaView>
  )
}

const styles = StyleSheet.create({
  safeArea: {
    flex: 1,
    backgroundColor: '#f2efe8',
  },
  container: {
    padding: 24,
    gap: 20,
  },
  kicker: {
    textTransform: 'uppercase',
    letterSpacing: 2,
    color: '#cc5803',
    fontWeight: '700',
    marginTop: 12,
  },
  title: {
    fontSize: 38,
    lineHeight: 40,
    fontWeight: '800',
    color: '#152238',
  },
  subtitle: {
    fontSize: 16,
    lineHeight: 24,
    color: '#435064',
  },
  heroCard: {
    borderRadius: 24,
    padding: 20,
    backgroundColor: '#152238',
  },
  heroTitle: {
    color: '#ffbf69',
    fontSize: 18,
    fontWeight: '700',
    marginBottom: 8,
  },
  heroCopy: {
    color: '#f4f7fb',
    fontSize: 16,
    lineHeight: 24,
  },
  list: {
    gap: 12,
  },
  listItem: {
    flexDirection: 'row',
    gap: 10,
    padding: 16,
    borderRadius: 18,
    backgroundColor: '#ffffff',
  },
  bullet: {
    fontSize: 18,
    color: '#cc5803',
  },
  listText: {
    flex: 1,
    fontSize: 15,
    color: '#20314b',
    lineHeight: 22,
  },
})