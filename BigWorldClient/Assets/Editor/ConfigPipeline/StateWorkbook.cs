using System;
using System.Collections.Generic;
using System.Linq;

namespace BigWorldClient
{
    public static class StateWorkbook
    {
        public static ExportResult Export(bool withCurves)
        {
            try
            {
                var outputs = new List<string>();
                var definitions = new[]
                {
                    ConfigTableDefinitions.StateTransitionTable,
                    ConfigTableDefinitions.PhaseTable,
                    ConfigTableDefinitions.StateConfig
                };
                var tables = definitions.Select(def => ConfigTableExporter.Prepare(def, withCurves, outputs)).ToArray();
                for (int i = 0; i < definitions.Length; i++)
                    ConfigTableExporter.WriteTable(definitions[i], tables[i], outputs);
                MoveStateMappingGenerator.Generate();
                return ExportResult.Ok(outputs.ToArray());
            }
            catch (Exception e)
            {
                return ExportResult.Fail(e.Message);
            }
        }

        public static List<string[]> Descriptors(string path, List<string[]> rows)
        {
            if (rows.Count < 4) throw new InvalidOperationException("状态分页缺少数据");
            int[] columns = Enumerable.Range(0, rows[0].Length)
                .Where(i => rows[1][i] != "policy" && rows[0][i] != "target_events" && rows[0][i] != "blocks_travel").ToArray();
            return rows.Select(row => columns.Select(i => row[i]).ToArray()).ToList();
        }

        public static List<string[]> Transitions(string path, List<string[]> lower)
        {
            var events = Events(lower);
            var result = new List<string[]>
            {
                new[] { "layer", "source", "target_events", "blocks_travel" }.Concat(events).ToArray(),
                new[] { "string", "string", "string_array", "bool" }.Concat(events.Select(_ => "policy")).ToArray(),
                new[] { "both", "both", "both", "server" }.Concat(events.Select(_ => "both")).ToArray()
            };
            foreach (string layer in new[] { "Global", "LowerBody", "UpperBody" })
            {
                var rows = layer == "LowerBody" ? lower : ConfigTableExporter.ReadSheetRows(path, layer);
                if (rows.Count < 4 || !events.ToHashSet().SetEquals(Events(rows)))
                    throw new InvalidOperationException($"{layer} 的事件列与 LowerBody 不一致或缺少数据");
                int Column(string name, string type, string endpoint)
                {
                    int index = Array.IndexOf(rows[0], name);
                    if (index < 0 || rows[1][index] != type || rows[2][index] != endpoint)
                        throw new InvalidOperationException($"{layer} 缺少 {name} 或列类型、使用端有误");
                    return index;
                }
                if (layer == "UpperBody" && rows[0].Length != events.Length + 2)
                    throw new InvalidOperationException("UpperBody 存在未识别的列");
                int state = layer == "Global" ? Column("phase", "string", "server") : Column("state", "string", "both");
                int targets = Column("target_events", "string_array", "both");
                int travel = layer == "LowerBody" ? Column("blocks_travel", "bool", "server") : -1;
                int[] policies = events.Select(name => Column(name, "policy", "both")).ToArray();
                foreach (var row in rows.Skip(3))
                {
                    if (row.All(string.IsNullOrEmpty)) continue;
                    if (policies.Any(i => row[i].Length == 0))
                        throw new InvalidOperationException($"{layer} 的 {row[state]} 有未填写的事件策略");
                    if (travel >= 0 && row[travel].Length == 0)
                        throw new InvalidOperationException($"{row[state]} 缺少 blocks_travel");
                    var entry = new[] { layer, row[state], row[targets], travel >= 0 ? row[travel] : "" };
                    result.Add(entry.Concat(policies.Select(i => row[i])).ToArray());
                }
            }
            return result;
        }

        static string[] Events(List<string[]> rows)
        {
            if (rows.Count < 4 || rows[0].Distinct().Count() != rows[0].Length)
                throw new InvalidOperationException("状态分页缺少数据或存在重复列");
            return rows[0].Where((name, i) => rows[1][i] == "policy").ToArray();
        }
    }
}
