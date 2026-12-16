import { toJsonString } from "@bufbuild/protobuf";
import styles from "./App.module.scss";
import { GetConfigResponseSchema } from "./gen/hound_pb";
import { useConfig } from "./useConfig";

function App() {
    const { config } = useConfig();
    return (
        <>
            <h1>Config</h1>
            <div className={styles.label}>
                <pre>
                    {config === undefined
                        ? null
                        : toJsonString(GetConfigResponseSchema, config, {
                              prettySpaces: 2,
                          })}
                </pre>
            </div>
        </>
    );
}

export default App;
