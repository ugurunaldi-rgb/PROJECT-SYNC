import { registerRootComponent } from 'expo';

import App from './App';
import './src/phoneJobs'; // the background task must be known before anything runs

// registerRootComponent calls AppRegistry.registerComponent('main', () => App);
// It also ensures that whether you load the app in Expo Go or in a native build,
// the environment is set up appropriately
registerRootComponent(App);
